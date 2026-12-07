package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
	boardserver "github.com/argus-foundry/takk/internal/server"
)

const pluginDir = "../../plugin"

// Branded values in the plugin are derived by hand. This fails on a rename
// until the rename checklist in docs/plugin.md is done.
func TestPluginNamesFollowBrand(t *testing.T) {
	var manifest struct{ Name string }
	raw, err := os.ReadFile(filepath.Join(pluginDir, ".claude-plugin/plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Name != brand.Name {
		t.Fatalf("plugin name %q, want %q (%v)", manifest.Name, brand.Name, err)
	}
	raw, err = os.ReadFile("../../.claude-plugin/marketplace.json")
	if err != nil {
		t.Fatal(err)
	}
	var marketplace struct {
		Name    string
		Plugins []struct{ Name, Source string }
	}
	if err := json.Unmarshal(raw, &marketplace); err != nil {
		t.Fatal(err)
	}
	if marketplace.Name != brand.Name || len(marketplace.Plugins) != 1 ||
		marketplace.Plugins[0].Name != brand.Name || marketplace.Plugins[0].Source != "./plugin" {
		t.Fatalf("marketplace does not register %q from ./plugin: %+v", brand.Name, marketplace)
	}
	raw, err = os.ReadFile(filepath.Join(pluginDir, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mcp struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &mcp); err != nil {
		t.Fatal(err)
	}
	server, ok := mcp.Servers[brand.Name]
	if !ok || len(mcp.Servers) != 1 || server.Command != "${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" || len(server.Args) != 1 || server.Args[0] != "mcp" {
		t.Fatalf("MCP config does not launch %q mcp: %+v", brand.Name, mcp.Servers)
	}
	launcher, err := os.ReadFile(filepath.Join(pluginDir, "scripts/board-cli.sh"))
	if err != nil || !bytes.Contains(launcher, []byte("module=github.com/argus-foundry/"+brand.Name+"\n")) {
		t.Fatalf("MCP launcher does not match the brand: %v", err)
	}
	connect, err := os.ReadFile(filepath.Join(pluginDir, "hooks/connect.ts"))
	if err != nil {
		t.Fatal(err)
	}
	prefix := brand.EnvPrefix()
	register, err := os.ReadFile(filepath.Join(pluginDir, "hooks/register.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	envReads := regexp.MustCompile(`\$\.env\.get\('([A-Z_]+)'\)`)
	want := map[string]bool{"HOME": true, "XDG_CONFIG_HOME": true}
	for _, name := range []string{"TOKEN", "TOKEN_FILE", "PORT", "DATA_DIR", "CONFIG", "AUTOSTART", "PLUGIN_DISABLED"} {
		want[prefix+name] = true
	}
	for _, source := range [][]byte{connect, register} {
		for _, match := range envReads.FindAllSubmatch(source, -1) {
			key := string(match[1])
			if !want[key] {
				t.Errorf("unexpected environment lookup %s", key)
			}
			delete(want, key)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing environment lookups: %v", want)
	}
	if !bytes.Contains(connect, []byte("PRODUCT = '"+brand.Name+"'")) ||
		!bytes.Contains(connect, []byte("${root}/"+brand.Name)) ||
		!bytes.Contains(connect, []byte("${home}/."+brand.Name+"/data")) ||
		!bytes.Contains(register, []byte("[await cliPath($), 'serve']")) {
		t.Fatal("the plugin's paths or commands do not match the brand")
	}
	atoms := regexp.MustCompile(`atom\(\{ plugin: '([^']+)'`).FindAllSubmatch(register, -1)
	if len(atoms) != 2 {
		t.Fatalf("brand check expected two state atoms, got %d", len(atoms))
	}
	for _, match := range atoms {
		if string(match[1]) != brand.Name {
			t.Errorf("state atom uses %q, want %q", match[1], brand.Name)
		}
	}
	state, err := os.ReadFile(filepath.Join(pluginDir, "types/index.d.ts"))
	if err != nil || !bytes.Contains(state, []byte("\n    "+brand.Name+": {")) {
		t.Fatalf("state declarations do not match the brand: %v", err)
	}
}

// Skills and the mod's agent-facing text stay brand-free.
func TestPluginSkillsAreBrandFree(t *testing.T) {
	for _, path := range []string{"skills/board-usage/SKILL.md", "skills/board-turn-check/SKILL.md", "skills/quickstart/SKILL.md", "hooks/wake.ts"} {
		raw, err := os.ReadFile(filepath.Join(pluginDir, path))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(raw)), brand.Name) {
			t.Errorf("%s mentions the product name", path)
		}
	}
}

// The mod polls over REST with an init credential. This runs the same calls
// against the real handlers in a temp data directory.
func TestInitCredentialDrivesTheModsPolling(t *testing.T) {
	ctx := context.Background()
	s, cfg := newInitService(t)
	if err := initCommand(ctx, cfg, s, "/work/demo", nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	boardserver.Mount(mux, s, true)
	server := httptest.NewServer(mux)
	defer server.Close()
	secret, err := resolveToken(cfg, func(string) string { return "" }, "/work/demo")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(method, server.URL+"/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode/100 != 2 {
			t.Fatalf("%s %s: %d %v", method, path, res.StatusCode, out)
		}
		return out
	}
	resolved := call("POST", "/boards/resolve", "{}")
	id := int64(resolved["id"].(float64))
	idPath := "/boards/" + strings.TrimSpace(string(mustJSON(id)))
	call("POST", idPath+"/items", `{"kind":"fyi","subject":"hello","body":"world"}`)
	counts := call("GET", idPath+"/items?limit=1", "")["counts"].(map[string]any)
	if counts["open"].(float64) != 1 {
		t.Fatalf("counts: %v", counts)
	}
	inbox := call("GET", "/inbox?board_id="+strings.TrimSpace(string(mustJSON(id)))+"&limit=100", "")
	if notices, ok := inbox["notices"].([]any); !ok || len(notices) != 0 {
		t.Fatalf("inbox: %v", inbox)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
