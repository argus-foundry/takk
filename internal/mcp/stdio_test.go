package mcp

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const initializeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`

// A client that sends one request and closes its end still gets the reply.
func TestRepliesSurviveEndOfInput(t *testing.T) {
	unused := func(context.Context) (string, string, error) { return "", "", errors.New("unused") }
	for name, serve := range map[string]func(context.Context, sdk.Transport) error{
		"proxy":    func(ctx context.Context, tr sdk.Transport) error { return Proxy(ctx, unused, nil, tr) },
		"disabled": ServeDisabled,
	} {
		for ending, input := range map[string]string{"newline": initializeRequest + "\n", "no newline": initializeRequest} {
			t.Run(name+"/"+ending, func(t *testing.T) {
				for range 20 {
					var out strings.Builder
					start := time.Now()
					must(t, serve(t.Context(), StdioTransport(io.NopCloser(strings.NewReader(input)), &out)))
					if !strings.Contains(out.String(), `"serverInfo"`) || time.Since(start) >= replyGrace {
						t.Fatalf("no prompt reply before exit after %s: %q", time.Since(start), out.String())
					}
				}
			})
		}
	}
}

// End of input waits only for replies that are still coming, and not forever.
func TestEndOfInputWait(t *testing.T) {
	const call = `{"jsonrpc":"2.0","id":7,"method":"tools/call"}` + "\n"
	for name, tc := range map[string]struct {
		input string
		waits bool
	}{
		"unanswered":   {call, true},
		"batch":        {"[" + strings.TrimSpace(call) + "]\n", true},
		"cancelled":    {call + `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}` + "\n", false},
		"subscription": {`{"jsonrpc":"2.0","id":8,"method":"subscriptions/listen"}` + "\n", false},
		"object id":    {`{"jsonrpc":"2.0","id":{},"method":"ping"}` + "\n", false},
		"array cancel": {`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":[1]}}` + "\n", false},
		"notification": {`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			const grace = 200 * time.Millisecond
			transport := stdioTransport(io.NopCloser(strings.NewReader(tc.input)), io.Discard, grace).(*sdk.IOTransport)
			start := time.Now()
			_, err := io.ReadAll(transport.Reader)
			must(t, err)
			if waited := time.Since(start) >= grace; waited != tc.waits {
				t.Fatalf("waited %s", time.Since(start))
			}
		})
	}
}
