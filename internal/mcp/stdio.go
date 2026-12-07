package mcp

import (
	"context"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// replyGrace bounds how long end of input waits for replies still being
// prepared, so a long-polling call cannot keep the process alive.
const replyGrace = 5 * time.Second

// flushOnEOF holds back the end of a client's input until every request read
// from it has been answered. The SDK refuses to write once reading has ended,
// which drops the reply to a request that was piped in.
type flushOnEOF struct{ sdk.Transport }

func (t flushOnEOF) Connect(ctx context.Context) (sdk.Connection, error) {
	conn, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &flushingConn{Connection: conn, pending: map[jsonrpc.ID]bool{}, answered: make(chan struct{}, 1)}, nil
}

type flushingConn struct {
	sdk.Connection
	mu       sync.Mutex
	pending  map[jsonrpc.ID]bool
	answered chan struct{}
}

func (c *flushingConn) Read(ctx context.Context) (jsonrpc.Message, error) {
	message, err := c.Connection.Read(ctx)
	if err != nil {
		c.drain(ctx)
		return nil, err
	}
	if request, ok := message.(*jsonrpc.Request); ok && request.IsCall() {
		c.mu.Lock()
		c.pending[request.ID] = true
		c.mu.Unlock()
	}
	return message, nil
}

func (c *flushingConn) Write(ctx context.Context, message jsonrpc.Message) error {
	err := c.Connection.Write(ctx, message)
	if response, ok := message.(*jsonrpc.Response); ok {
		c.mu.Lock()
		delete(c.pending, response.ID)
		c.mu.Unlock()
		select {
		case c.answered <- struct{}{}:
		default:
		}
	}
	return err
}

func (c *flushingConn) drain(ctx context.Context) {
	timeout := time.After(replyGrace)
	for {
		c.mu.Lock()
		waiting := len(c.pending)
		c.mu.Unlock()
		if waiting == 0 {
			return
		}
		select {
		case <-c.answered:
		case <-ctx.Done():
			return
		case <-timeout:
			return
		}
	}
}
