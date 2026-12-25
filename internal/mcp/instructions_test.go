package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestInstructionsFollowKindSettings(t *testing.T) {
	f := setup(t)
	server, session := startHTTP(t, f)
	first := session.InitializeResult().Instructions
	for _, want := range []string{"Core rules:", "## Decision (decision)", "## FYI (fyi)", "## Action (action)", "## Todo (todo)",
		"A sent-back action or todo", "a sent-back todo was not started",
		"call board_kinds if unsure: the list may have changed"} {
		if !strings.Contains(first, want) {
			t.Fatalf("instructions miss %q:\n%s", want, first)
		}
	}
	decision, _ := board.DefaultGuidance("decision")
	if !strings.Contains(first, decision) {
		t.Fatalf("instructions miss the default decision guidance:\n%s", first)
	}

	ctx := t.Context()
	_, err := f.service.SetKindGuidance(ctx, "decision", "Ask only about product direction.")
	must(t, err)
	_, err = f.service.SetKindEnabled(ctx, "todo", false)
	must(t, err)
	_, err = f.service.CreateSettingsKind(ctx, board.KindDraft{Key: "local/release-note", Label: "Release note", Guidance: "Post one per shipped change."})
	must(t, err)

	if session.InitializeResult().Instructions != first {
		t.Fatal("a running session's instructions changed")
	}
	next := connectHTTP(t, server, f.agent.Secret).InitializeResult().Instructions
	for _, want := range []string{"Ask only about product direction.", "## Release note (local/release-note)\nPost one per shipped change."} {
		if !strings.Contains(next, want) {
			t.Fatalf("new session instructions miss %q:\n%s", want, next)
		}
	}
	if strings.Contains(next, "(todo)") || strings.Contains(next, decision) {
		t.Fatalf("new session instructions keep stale kinds:\n%s", next)
	}

	// The stdio proxy relays the daemon's instructions.
	proxy := startProxy(t, func(context.Context) (string, string, error) { return server.URL, f.agent.Secret, nil })
	if got := proxy.InitializeResult().Instructions; got != next {
		t.Fatalf("proxy instructions differ:\n%s", got)
	}
}

func TestProxyInstructionsWithoutDaemon(t *testing.T) {
	proxy := startProxy(t, func(context.Context) (string, string, error) { return "", "", errors.New("no daemon") })
	got := proxy.InitializeResult().Instructions
	if !strings.Contains(got, "Core rules:") || !strings.Contains(got, "Call board_kinds") || strings.Contains(got, "## ") {
		t.Fatalf("fallback instructions:\n%s", got)
	}
	unreachable := startProxy(t, func(context.Context) (string, string, error) { return "http://127.0.0.1:1", "secret", nil })
	if unreachable.InitializeResult().Instructions != got {
		t.Fatal("an unreachable daemon should give the fallback instructions")
	}
}

func TestInstructionsLimit(t *testing.T) {
	long := strings.Repeat("x", 4000)
	var kinds []board.Kind
	for i := range 10 {
		kinds = append(kinds, board.Kind{Key: "local/k" + string(rune('a'+i)), Label: "K", Purpose: long})
	}
	got := Instructions(kinds)
	if len(got) > instructionsLimit+200 || !strings.Contains(got, "More kinds, without guidance here: ") || !strings.HasSuffix(got, staleNotice) {
		t.Fatalf("long instructions: %d bytes", len(got))
	}
	if empty := Instructions(nil); !strings.Contains(empty, "No kinds are on") {
		t.Fatalf("empty instructions:\n%s", empty)
	}
}

func failingConnection(context.Context) (string, string, error) {
	return "", "", errors.New("tool calls are not used here")
}

func startProxy(t *testing.T, connection func(context.Context) (string, string, error)) *sdk.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	handlerTransport, clientTransport := sdk.NewInMemoryTransports()
	proxyErr := make(chan error, 1)
	go func() { proxyErr <- Proxy(ctx, failingConnection, connection, handlerTransport) }()
	t.Cleanup(func() {
		cancel()
		must(t, <-proxyErr)
	})
	return connect(t, clientTransport)
}
