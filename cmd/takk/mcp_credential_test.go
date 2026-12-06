package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/mcp"
	boardserver "github.com/argus-foundry/takk/internal/server"
)

type credentialHarness struct {
	cfg     config.Config
	service *board.Service
	server  *httptest.Server
	record  serverRecord
	project string
}

// newCredentialHarness runs a board server on a temporary data directory and
// port, registered the way a managed daemon is, and chdirs into a project
// directory that has never used the board.
func newCredentialHarness(t *testing.T) *credentialHarness {
	t.Helper()
	ctx := t.Context()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	for _, name := range []string{"DATA_DIR", "CONFIG", "TOKEN", "TOKEN_FILE", "PORT", "LISTEN_ADDRESS"} {
		t.Setenv(brand.EnvPrefix()+name, "")
	}
	project := t.TempDir() + "/fresh-project"
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewUnstartedServer(mux)
	t.Cleanup(server.Close)
	cfg.Port = server.Listener.Addr().(*net.TCPAddr).Port
	t.Setenv(brand.EnvPrefix()+"PORT", strconv.Itoa(cfg.Port))
	service, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeDB() })
	record, err := registerServer(cfg, "http://"+cfg.Address())
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(instanceHeader, record.instance())
		w.WriteHeader(http.StatusNoContent)
	})
	boardserver.Mount(mux, service, true)
	server.Start()
	return &credentialHarness{cfg: cfg, service: service, server: server, record: record, project: mcpProjectName(project)}
}

func (h *credentialHarness) authenticates(t *testing.T, secret string) bool {
	t.Helper()
	_, err := h.service.Authenticate(t.Context(), board.Bearer(secret))
	return err == nil
}

func (h *credentialHarness) fileSecret(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(tokenFilePath(h.cfg, h.project))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

// The hook path (init rotates the credential) and the proxy path (registers
// when missing) can run at the same moment. Whatever order they land in, the
// stored credential must be the one the server accepts.
func TestConcurrentRegistrationLeavesAValidCredential(t *testing.T) {
	h := newCredentialHarness(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	principal := projectPrincipal("agent-"+h.project, h.project, "default")
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%3 == 0 {
				_, _, err := fileCredential(ctx, h.cfg, h.service, "tokens", h.project+".token", principal, false)
				errs <- err
				return
			}
			_, err := bootstrapMCPCredential(ctx, h.cfg, "http://"+h.cfg.Address(), h.project)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("registration: %v", err)
		}
	}
	if secret := h.fileSecret(t); !h.authenticates(t, secret) {
		t.Fatal("the stored project credential is not accepted by the server")
	}
	tokens, err := h.service.Tokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	active := 0
	for _, token := range tokens {
		if token.PrincipalID == principal.ID && !token.Revoked {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("active project credentials = %d, want 1", active)
	}
}

// Registering for a new project right after the server restarted on the same
// data directory and port must hand back a credential the new process accepts.
func TestRegistrationAfterServerRestart(t *testing.T) {
	h := newCredentialHarness(t)
	ctx := t.Context()
	origin := "http://" + h.cfg.Address()
	if _, err := bootstrapMCPCredential(ctx, h.cfg, origin, "before-restart"); err != nil {
		t.Fatal(err)
	}
	h.server.Close()
	listener, err := net.Listen("tcp", h.cfg.Address())
	if err != nil {
		t.Skipf("port was taken during the restart: %v", err)
	}
	mux := http.NewServeMux()
	restarted := httptest.NewUnstartedServer(mux)
	restarted.Listener.Close()
	restarted.Listener = listener
	record, err := registerServer(h.cfg, origin)
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(instanceHeader, record.instance())
		w.WriteHeader(http.StatusNoContent)
	})
	boardserver.Mount(mux, h.service, true)
	restarted.Start()
	defer restarted.Close()
	secret, err := bootstrapMCPCredential(ctx, h.cfg, origin, "after-restart")
	if err != nil {
		t.Fatal(err)
	}
	if !h.authenticates(t, secret) {
		t.Fatal("credential registered after the restart is not accepted")
	}
	got, _, err := mcpConnection(ctx)
	if err != nil || got != origin {
		t.Fatalf("connection after restart: origin %q, %v", got, err)
	}
}

func TestMCPConnectionRecoversFromARejectedCredential(t *testing.T) {
	h := newCredentialHarness(t)
	ctx := t.Context()
	origin := "http://" + h.cfg.Address()
	got, first, err := mcpConnection(ctx)
	if err != nil || got != origin {
		t.Fatalf("first connection: %q, %v", got, err)
	}
	principal := projectPrincipal("agent-"+h.project, h.project, "default")

	// Another process rotated the credential after this call read the file.
	rotated, _, err := fileCredential(ctx, h.cfg, h.service, "tokens", h.project+".token", principal, false)
	if err != nil || rotated == first {
		t.Fatalf("rotation: %v", err)
	}
	_, retry, err := mcpConnection(mcp.WithRejectedSecret(ctx, first))
	if err != nil || retry != rotated {
		t.Fatalf("changed file: got a new secret = %v, %v", retry != first, err)
	}

	// The server refuses the credential this process registered: register once more.
	tokens, err := h.service.Tokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range tokens {
		if token.PrincipalID == principal.ID && !token.Revoked {
			if err := h.service.RevokeToken(ctx, token.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	bootstrapped.Store(h.project, rotated)
	_, again, err := mcpConnection(mcp.WithRejectedSecret(ctx, rotated))
	if err != nil || again == rotated || !h.authenticates(t, again) {
		t.Fatalf("re-registration: new valid secret = %v, %v", again != rotated && h.authenticates(t, again), err)
	}

	// A credential this process did not register is left for the user to fix.
	bootstrapped.Delete(h.project)
	_, same, err := mcpConnection(mcp.WithRejectedSecret(ctx, again))
	if err != nil || same != again {
		t.Fatalf("foreign credential: changed = %v, %v", same != again, err)
	}
}

// Starting a session registers the project credential, so the band finds the board
// before the agent's first tool call; a second start reuses it.
func TestSessionStartRegistersTheProjectCredential(t *testing.T) {
	h := newCredentialHarness(t)
	if _, err := os.Stat(tokenFilePath(h.cfg, h.project)); err == nil {
		t.Fatal("the harness project already has a credential")
	}
	origin, secret, err := mcpStartConnection(t.Context())
	if err != nil || origin != "http://"+h.cfg.Address() || !h.authenticates(t, secret) || h.fileSecret(t) != secret {
		t.Fatalf("start = %q, %v; want a registered, stored credential", origin, err)
	}
	again, _, err := mcpStartConnection(t.Context())
	if err != nil || again != origin {
		t.Fatalf("second start = %q, %v", again, err)
	}
}

// With no server, starting a session fails soft: no credential, an unavailable error
// the first tool call can retry.
func TestSessionStartWithoutAServerRegistersNothing(t *testing.T) {
	h := newCredentialHarness(t)
	h.server.Close()
	if _, _, err := mcpStartConnection(t.Context()); !errors.Is(err, mcp.ErrServerUnavailable) {
		t.Fatalf("err = %v, want server unavailable", err)
	}
	if _, err := os.Stat(tokenFilePath(h.cfg, h.project)); err == nil {
		t.Fatal("a credential was written with no server")
	}
}
