package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/mcp"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func runMCP(ctx context.Context) error {
	if mcp.IsDisabled(os.Getenv) {
		return mcp.ServeDisabled(ctx, &sdk.StdioTransport{})
	}
	go registerEagerly(ctx)
	return mcp.Proxy(ctx, mcpConnection, mcpStartConnection, &sdk.StdioTransport{})
}

const (
	eagerRetry  = time.Second
	eagerWindow = 2 * time.Minute
)

// registerEagerly registers this project's credential as the session starts, so the
// plugin's band finds the board without waiting for the agent's first tool call. It is
// fail-soft: while the server is not up it retries about once a second for two minutes,
// and any other failure ends it quietly; the first tool call then registers as before.
func registerEagerly(ctx context.Context) {
	deadline := time.Now().Add(eagerWindow)
	for {
		_, _, err := mcpConnection(ctx)
		if err == nil || !errors.Is(err, mcp.ErrServerUnavailable) || time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eagerRetry):
		}
	}
}

// mcpStartConnection resolves the credential for the session's initialize. A project
// with none yet is registered here (once the server is up); when that fails the caller
// falls back to the core rules and the first tool call tries again.
func mcpStartConnection(ctx context.Context) (string, string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	secret, err := resolveToken(cfg, os.Getenv, cwd)
	if errors.Is(err, errProjectCredentialMissing) {
		project := mcpProjectName(cwd)
		if secret, err = bootstrapMCPCredential(ctx, cfg, mcpOrigin(cfg), project); err == nil {
			bootstrapped.Store(project, secret)
		}
	}
	if err != nil {
		return "", "", err
	}
	return mcpOrigin(cfg), secret, nil
}

// mcpOrigin is always the loopback address, even when the board is also
// reachable through its browser domain: the MCP endpoint refuses any other
// Host header, and the proxy only ever talks to the local server.
func mcpOrigin(cfg config.Config) string {
	if cfg.TLSCertFile != "" {
		return "https://" + cfg.Address()
	}
	return "http://" + cfg.Address()
}

func mcpConnection(ctx context.Context) (string, string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", "", mcp.SetupError(err.Error())
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	origin := mcpOrigin(cfg)
	project := mcpProjectName(cwd)
	secret, err := resolveToken(cfg, os.Getenv, cwd)
	switch {
	case errors.Is(err, errProjectCredentialMissing):
		secret, err = bootstrapMCPCredential(ctx, cfg, origin, project)
		if err == nil {
			bootstrapped.Store(project, secret)
		}
	case err != nil:
		err = mcp.SetupError(err.Error())
	case mcp.RejectedSecret(ctx) == secret:
		// The server refused the secret in the file. Register again only when this
		// process created it; a credential from elsewhere is the user's to fix.
		if made, _ := bootstrapped.Load(project); made == secret {
			secret, err = bootstrapMCPCredential(ctx, cfg, origin, project)
			if err == nil {
				bootstrapped.Store(project, secret)
			}
		}
	}
	if err != nil {
		return "", "", err
	}
	return origin, secret, nil
}

// bootstrapped remembers the credentials this proxy process registered, by project.
var bootstrapped sync.Map

func bootstrapMCPCredential(ctx context.Context, cfg config.Config, origin, project string) (string, error) {
	// Only register against the database of a running, managed loopback daemon.
	record, err := readServer(cfg.DataDir)
	if err != nil || record.Origin != origin || record.Config != configDigest(cfg) ||
		record.request(ctx, http.MethodGet, "/healthz") != nil {
		return "", mcp.ErrServerUnavailable
	}
	if _, err := os.Stat(cfg.DatabasePath()); err != nil {
		return "", mcp.SetupError("Could not find the local board database")
	}
	service, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		return "", mcp.SetupError("Could not open the local board database")
	}
	defer closeDB()
	reviewer, err := localReviewerToken(cfg)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", mcp.SetupError("Could not read the local reviewer credential")
	}
	principal := projectPrincipal("agent-"+project, project, "default")
	prepareReview := func(secret string) error {
		if reviewer == "" {
			return nil
		}
		_, err := service.PrepareLocalReview(ctx, board.Bearer(secret), board.Bearer(reviewer))
		return err
	}
	secret, _, err := registerFileCredential(ctx, cfg, service, "tokens", project+".token", principal, true, prepareReview)
	if err != nil {
		return "", mcp.SetupError(fmt.Sprintf("Could not register the project credential: %v", err))
	}
	return secret, nil
}
