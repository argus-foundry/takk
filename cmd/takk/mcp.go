package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/mcp"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func runMCP(ctx context.Context) error {
	if mcp.IsDisabled(os.Getenv) {
		return mcp.ServeDisabled(ctx, &sdk.StdioTransport{})
	}
	return mcp.Proxy(ctx, mcpConnection, mcpExistingConnection, &sdk.StdioTransport{})
}

// mcpExistingConnection resolves an existing credential without registering
// the project, so starting a session has no side effects.
func mcpExistingConnection(context.Context) (string, string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	secret, err := resolveToken(cfg, os.Getenv, cwd)
	if err != nil {
		return "", "", err
	}
	origin := "http://" + cfg.Address()
	if cfg.TLSCertFile != "" {
		origin = "https://" + cfg.Address()
	}
	if cfg.UsesDomain() {
		origin = cfg.ReviewOrigin()
	}
	return origin, secret, nil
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
	origin := "http://" + cfg.Address()
	if cfg.TLSCertFile != "" {
		origin = "https://" + cfg.Address()
	}
	secret, err := resolveToken(cfg, os.Getenv, cwd)
	if errors.Is(err, errProjectCredentialMissing) {
		secret, err = bootstrapMCPCredential(ctx, cfg, origin, mcpProjectName(cwd))
	} else if err != nil {
		err = mcp.SetupError(err.Error())
	}
	if err != nil {
		return "", "", err
	}
	if cfg.UsesDomain() {
		origin = cfg.ReviewOrigin()
	}
	return origin, secret, nil
}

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
