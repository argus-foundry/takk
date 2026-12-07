package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// replyGrace bounds how long end of input waits for replies still being
// prepared, so a long-polling call cannot keep the process alive.
const replyGrace = 5 * time.Second

// StdioTransport is the SDK's newline-delimited transport over in and out,
// with the end of input held back until every request read has been answered.
// The SDK refuses to write once reading has ended, which drops the reply to a
// request that was piped in. It watches the bytes rather than wrapping the
// SDK's connection, which has unexported behaviour a wrapper would hide.
func StdioTransport(in io.ReadCloser, out io.Writer) sdk.Transport {
	return stdioTransport(in, out, replyGrace)
}

func stdioTransport(in io.ReadCloser, out io.Writer, grace time.Duration) sdk.Transport {
	r := &replies{in: in, out: out, grace: grace, pending: map[any]bool{},
		changed: make(chan struct{}, 1), closed: make(chan struct{})}
	return &sdk.IOTransport{Reader: r, Writer: replyWriter{r}}
}

type replies struct {
	in      io.ReadCloser
	out     io.Writer
	grace   time.Duration
	partial []byte // input that does not yet make a whole JSON value
	changed chan struct{}
	closed  chan struct{}
	once    sync.Once

	mu      sync.Mutex
	pending map[any]bool // ids of requests awaiting a reply
}

type frame struct {
	ID     any    `json:"id"`
	Method string `json:"method"`
	Params struct {
		RequestID any `json:"requestId"`
	} `json:"params"`
}

// usable reports whether id is a JSON-RPC request id. Anything else is left to
// the SDK to reject, and must not be used as a map key.
func usable(id any) bool {
	switch id.(type) {
	case string, float64:
		return true
	}
	return false
}

// frames decodes one JSON value, which holds a message or a batch of them.
func frames(value []byte) []frame {
	var batch []frame
	if json.Unmarshal(value, &batch) == nil {
		return batch
	}
	var one frame
	if json.Unmarshal(value, &one) == nil {
		return []frame{one}
	}
	return nil
}

// observe notes the requests in input before the SDK sees them. It splits on
// JSON values, not newlines, because the SDK handles a final request that has
// none as soon as the value is complete.
func (r *replies) observe(input []byte) {
	r.partial = append(r.partial, input...)
	decoder := json.NewDecoder(bytes.NewReader(r.partial))
	var read int64
	for {
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			if err != io.EOF && err != io.ErrUnexpectedEOF {
				// The SDK ends the session on input that is not JSON.
				read = int64(len(r.partial))
			}
			break
		}
		read = decoder.InputOffset()
		r.sent(value)
	}
	r.partial = r.partial[read:]
}

func (r *replies) sent(value []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range frames(value) {
		switch {
		case f.Method == "notifications/cancelled" && usable(f.Params.RequestID):
			delete(r.pending, f.Params.RequestID)
		// A subscription is answered only when it is cancelled.
		case f.Method != "" && usable(f.ID) && f.Method != "subscriptions/listen":
			r.pending[f.ID] = true
		}
	}
}

func (r *replies) Read(p []byte) (int, error) {
	n, err := r.in.Read(p)
	r.observe(p[:n])
	if err != nil {
		if n > 0 {
			// The SDK has not seen these bytes yet; report the end next time.
			return n, nil
		}
		r.drain()
	}
	return n, err
}

func (r *replies) drain() {
	timeout := time.After(r.grace)
	for {
		r.mu.Lock()
		waiting := len(r.pending)
		r.mu.Unlock()
		if waiting == 0 {
			return
		}
		select {
		case <-r.changed:
		case <-r.closed:
			return
		case <-timeout:
			return
		}
	}
}

func (r *replies) Close() error {
	r.once.Do(func() { close(r.closed) })
	return r.in.Close()
}

type replyWriter struct{ r *replies }

// Write receives one whole message, or batch, per call.
func (w replyWriter) Write(p []byte) (int, error) {
	n, err := w.r.out.Write(p)
	w.r.mu.Lock()
	for _, f := range frames(bytes.TrimSpace(p)) {
		if f.Method == "" && usable(f.ID) {
			delete(w.r.pending, f.ID)
		}
	}
	w.r.mu.Unlock()
	select {
	case w.r.changed <- struct{}{}:
	default:
	}
	return n, err
}

// Close leaves standard output open, as the SDK's stdio transport does.
func (replyWriter) Close() error { return nil }
