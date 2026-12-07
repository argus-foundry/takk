package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/argus-foundry/takk/internal/brand"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// DisabledEnv names the variable that turns the plugin off for a session. A
// host that launches agent sessions with its own board integration sets it so
// this server stays out of them.
func DisabledEnv() string { return brand.EnvPrefix() + "PLUGIN_DISABLED" }

// IsDisabled reports whether the opt-out variable holds a truthy value
// ("1", "true" or "yes", in any case).
func IsDisabled(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(DisabledEnv()))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

const disabledInstructions = "The board plugin is disabled in this environment. No board tools are available here, so do not look for them or try to reach the board another way."

// ServeDisabled runs a stdio server that connects cleanly, exposes no tools
// and tells the agent the board plugin is off. It never reads a credential or
// contacts the daemon.
func ServeDisabled(ctx context.Context, transport sdk.Transport) error {
	server := sdk.NewServer(&sdk.Implementation{Name: brand.Name}, &sdk.ServerOptions{Instructions: disabledInstructions})
	err := server.Run(ctx, flushOnEOF{transport})
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}
