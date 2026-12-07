package mcp

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type writeBuffer struct{ strings.Builder }

func (*writeBuffer) Close() error { return nil }

// A client that sends one request and closes its end still gets the reply.
func TestRepliesSurviveEndOfInput(t *testing.T) {
	request := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}` + "\n"
	unused := func(context.Context) (string, string, error) { return "", "", errors.New("unused") }
	for name, serve := range map[string]func(context.Context, sdk.Transport) error{
		"proxy":    func(ctx context.Context, tr sdk.Transport) error { return Proxy(ctx, unused, nil, tr) },
		"disabled": ServeDisabled,
	} {
		t.Run(name, func(t *testing.T) {
			for range 20 {
				var out writeBuffer
				must(t, serve(t.Context(), &sdk.IOTransport{Reader: io.NopCloser(strings.NewReader(request)), Writer: &out}))
				if !strings.Contains(out.String(), `"serverInfo"`) {
					t.Fatalf("no reply before exit: %q", out.String())
				}
			}
		})
	}
}
