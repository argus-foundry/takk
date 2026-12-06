package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	boardserver "github.com/argus-foundry/takk/internal/server"
	"github.com/argus-foundry/takk/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPCommand(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service, err := board.New(db, board.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	boardserver.Mount(mux, service, true)
	server := httptest.NewServer(mux)
	defer server.Close()

	token, err := service.CreateToken(ctx, board.Principal{ID: "agent", Role: board.Agent,
		Project: "example", Session: "session", Grants: board.GrantRead | board.GrantPost}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	proxyDir := filepath.Join(dir, "proxy")
	prefix := brand.EnvPrefix()
	t.Setenv(prefix+"DATA_DIR", proxyDir)
	t.Setenv(prefix+"TOKEN", token.Secret)
	t.Setenv(prefix+"PORT", strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port))
	t.Setenv(prefix+"LISTEN_ADDRESS", "127.0.0.1")
	t.Setenv(prefix+"CONFIG", "")
	t.Setenv(prefix+"PLUGIN_DISABLED", "") // a host such as Argus may set it in the test environment
	t.Setenv("TEST_MCP_COMMAND", "1")
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMCPCommandProcess$")
	client := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "board_post", Arguments: map[string]any{
		"kind": "fyi", "subject": "Stdio", "body": "Sent by the MCP command.",
	}})
	if err != nil || result.IsError {
		t.Fatalf("stdio post: %v, %+v", err, result)
	}
	snapshot, err := service.List(ctx, board.Bearer(token.Secret), 0, board.ListFilter{})
	if err != nil || len(snapshot.Items) != 1 || snapshot.Items[0].Subject != "Stdio" {
		t.Fatalf("daemon snapshot: %v, %+v", err, snapshot)
	}
	if _, err := os.Stat(proxyDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("proxy touched its local data directory: %v", err)
	}
}

func TestMCPCommandProcess(t *testing.T) {
	if os.Getenv("TEST_MCP_COMMAND") != "1" {
		return
	}
	if err := run([]string{"mcp"}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestMCPCommandFromUninitializedProject(t *testing.T) { uninitializedProject(t, false) }

// With the browser domain active the proxy must still use the loopback
// address: the MCP endpoint refuses the domain's Host header, which used to
// surface as a rejected credential on every call.
func TestMCPCommandFromUninitializedProjectWithDomainActive(t *testing.T) {
	uninitializedProject(t, true)
}

func uninitializedProject(t *testing.T, domain bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	prefix := brand.EnvPrefix()
	for _, name := range []string{"DATA_DIR", "CONFIG", "TOKEN", "TOKEN_FILE", "PORT", "LISTEN_ADDRESS", "PLUGIN_DISABLED"} {
		t.Setenv(prefix+name, "")
	}
	t.Setenv("TEST_MCP_COMMAND", "1")
	project := filepath.Join(t.TempDir(), "new-project")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewUnstartedServer(mux)
	defer server.Close()
	cfg.Port = server.Listener.Addr().(*net.TCPAddr).Port
	if domain {
		cfg.Setup.Address, cfg.Setup.DomainOrigin = "domain", "https://"+brand.DomainHost
		if !cfg.UsesDomain() {
			t.Fatal("test config does not activate the domain")
		}
	}
	service, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB()
	if _, err := ensureLocalConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fileCredential(ctx, cfg, service, "tokens", brand.Name+".token",
		projectPrincipal("agent-"+brand.Name, brand.Name, "default"), true); err != nil {
		t.Fatal(err)
	}
	reviewer, _, err := fileCredential(ctx, cfg, service, localCredentialDir, reviewerFile, localReviewer, true)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMCPCommandProcess$")
	cmd.Dir = project
	client := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 16 {
		t.Fatalf("offline tool count = %d, want 16", len(tools.Tools))
	}
	post := &sdk.CallToolParams{Name: "board_post", Arguments: map[string]any{
		"kind": "fyi", "subject": "First post", "body": "Sent by an uninitialized project.",
	}}
	result, err := session.CallTool(ctx, post)
	if err != nil || !result.IsError || len(result.Content) != 1 ||
		!strings.Contains(fmt.Sprint(result.Content[0]), "server not running, run ./start.sh or /"+brand.Name+":quickstart") {
		t.Fatalf("offline post: %v, %+v", err, result)
	}
	path := tokenFilePath(cfg, "new-project")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("offline call wrote a credential: %v", err)
	}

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
	result, err = session.CallTool(ctx, post)
	if err != nil || result.IsError {
		t.Fatalf("online post: %v, %+v", err, result)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("credential mode = %o", info.Mode().Perm())
	}
	secret, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := service.ResolveBoard(ctx, board.Bearer(strings.TrimSpace(string(secret))), 0)
	if err != nil || resolved.Name != "new-project" {
		t.Fatalf("project board: %+v, %v", resolved, err)
	}
	snapshot, err := service.List(ctx, board.Bearer(reviewer), resolved.ID, board.ListFilter{})
	if err != nil || len(snapshot.Items) != 1 || snapshot.Items[0].Subject != "First post" {
		t.Fatalf("reviewer snapshot: %+v, %v", snapshot, err)
	}
	files, err := os.ReadDir(project)
	if err != nil || len(files) != 0 {
		t.Fatalf("project files: %v, %v", files, err)
	}
}
