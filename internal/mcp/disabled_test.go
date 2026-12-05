package mcp

import (
	"context"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestIsDisabled(t *testing.T) {
	for value, want := range map[string]bool{"1": true, "true": true, "TRUE": true, " Yes ": true, "": false, "0": false, "false": false, "no": false, "on": false} {
		got := IsDisabled(func(key string) string {
			if key != DisabledEnv() {
				t.Fatalf("read %q, want %q", key, DisabledEnv())
			}
			return value
		})
		if got != want {
			t.Errorf("IsDisabled(%q) = %v, want %v", value, got, want)
		}
	}
	if DisabledEnv() != "TAKK_PLUGIN_DISABLED" {
		t.Fatalf("variable name %q", DisabledEnv())
	}
}

func TestServeDisabledExposesNoTools(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	handlerTransport, clientTransport := sdk.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- ServeDisabled(ctx, handlerTransport) }()
	t.Cleanup(func() {
		cancel()
		must(t, <-done)
	})
	session := connect(t, clientTransport)
	if got := session.InitializeResult().Instructions; !strings.Contains(got, "disabled in this environment") {
		t.Fatalf("instructions: %q", got)
	}
	tools, err := session.ListTools(ctx, nil)
	if err == nil && len(tools.Tools) != 0 {
		t.Fatalf("tools exposed: %+v", tools.Tools)
	}
}
