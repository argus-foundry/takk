package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func proxyWithConnection(t *testing.T, connection func(context.Context) (string, string, error)) *sdk.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	handlerTransport, clientTransport := sdk.NewInMemoryTransports()
	proxyErr := make(chan error, 1)
	go func() { proxyErr <- Proxy(ctx, connection, nil, handlerTransport) }()
	t.Cleanup(func() {
		cancel()
		must(t, <-proxyErr)
	})
	return connect(t, clientTransport)
}

func postFYI(t *testing.T, session *sdk.ClientSession) *sdk.CallToolResult {
	t.Helper()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: "board_post",
		Arguments: map[string]any{"kind": "fyi", "subject": "Recovery", "body": "Sent after a rejection."}})
	must(t, err)
	return result
}

// A server that refuses the request for a reason other than the credential
// must not be reported as a credential problem: the credential was valid.
func TestProxyReportsForbiddenWithoutBlamingTheCredential(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `Forbidden: invalid Host header "example.test"`, http.StatusForbidden)
	}))
	defer stub.Close()
	proxy := proxyWithConnection(t, func(context.Context) (string, string, error) { return stub.URL, "secret", nil })
	result := postFYI(t, proxy)
	text := resultText(result)
	if !result.IsError || !strings.Contains(text, "invalid Host header") || !strings.Contains(text, "credential was not the problem") ||
		strings.Contains(text, "credential rejected") || strings.Contains(text, "isn't accepted") {
		t.Fatalf("forbidden result = %v", text)
	}
}

func TestProxyNamesAnUnacceptedCredential(t *testing.T) {
	f := setup(t)
	server, _ := startHTTP(t, f)
	proxy := proxyWithConnection(t, func(context.Context) (string, string, error) {
		return server.URL, strings.Repeat("a", 43), nil
	})
	result := postFYI(t, proxy)
	text := resultText(result)
	if !result.IsError || !strings.Contains(text, "isn't accepted by the running server") || !strings.Contains(text, " status") {
		t.Fatalf("rejected result = %v", text)
	}
	if strings.Contains(text, "run ./start.sh") {
		t.Fatalf("a running server must not be told to start: %v", text)
	}
}

// A rejected secret that has since changed on disk, or been registered again,
// is retried once with the new value.
func TestProxyRetriesOnceWithAChangedCredential(t *testing.T) {
	f := setup(t)
	server, _ := startHTTP(t, f)
	var calls, rejectedSeen atomic.Int32
	proxy := proxyWithConnection(t, func(ctx context.Context) (string, string, error) {
		calls.Add(1)
		if RejectedSecret(ctx) != "" {
			rejectedSeen.Add(1)
			return server.URL, f.agent.Secret, nil
		}
		return server.URL, strings.Repeat("b", 43), nil
	})
	if result := postFYI(t, proxy); result.IsError {
		t.Fatalf("retry did not recover: %v", resultText(result))
	}
	if calls.Load() != 2 || rejectedSeen.Load() != 1 {
		t.Fatalf("connection calls = %d, with rejected secret = %d", calls.Load(), rejectedSeen.Load())
	}
}

func TestProxyDoesNotRetryTheSameCredential(t *testing.T) {
	f := setup(t)
	server, _ := startHTTP(t, f)
	var calls atomic.Int32
	proxy := proxyWithConnection(t, func(context.Context) (string, string, error) {
		calls.Add(1)
		return server.URL, strings.Repeat("c", 43), nil
	})
	if result := postFYI(t, proxy); !result.IsError {
		t.Fatal("an unknown credential must fail")
	}
	if calls.Load() != 2 {
		t.Fatalf("connection calls = %d, want one attempt and one recovery lookup", calls.Load())
	}
}

func resultText(result *sdk.CallToolResult) string {
	var out []string
	for _, c := range result.Content {
		if text, ok := c.(*sdk.TextContent); ok {
			out = append(out, text.Text)
		}
	}
	return strings.Join(out, "\n")
}
