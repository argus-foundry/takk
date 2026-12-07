//go:build e2e

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSettingsInChromium(t *testing.T) {
	prefix := brand.EnvPrefix()
	if os.Getenv(prefix+"E2E_BROWSER") != "1" {
		t.Skip("set TAKK_E2E_BROWSER=1 with Playwright and Chromium available")
	}
	node, err := exec.LookPath("node")
	browserCheck(t, err)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	browserCheck(t, os.MkdirAll(home, 0700))
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv(prefix+"CONFIG", "")
	t.Setenv(prefix+"LISTEN_ADDRESS", "")
	t.Setenv(prefix+"PORT", "")
	t.Setenv(prefix+"PLUGIN_DISABLED", "") // a host such as Argus may set it in the test environment
	desktop := launchOnboardingBrowserFixture(t, root, home, filepath.Join(root, "bin"))
	phone := launchOnboardingBrowserFixture(t, root, home, filepath.Join(root, "bin"))
	installBrowserTheme(t, desktop)
	installBrowserTheme(t, phone)
	publishBrowserHostKind(t, desktop)
	publishBrowserHostKind(t, phone)
	data := map[string]any{
		"desktop":        desktop,
		"phone":          phone,
		"executablePath": os.Getenv(prefix + "E2E_CHROMIUM"),
		"screenshots":    os.Getenv(prefix + "E2E_SCREENSHOTS"),
	}
	payload, err := json.Marshal(data)
	browserCheck(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "../../e2e/settings.cjs")
	cmd.Stdin = bytes.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("settings browser checks: %v\n%s", err, out)
	}
}

func installBrowserTheme(t *testing.T, fixture onboardingBrowserFixture) {
	t.Helper()
	// Scripted agent responding to "Make me a quiet harbor library with
	// pine-green ink, ivory cards, serif typography, and room to read."
	const source = `name = "Harbor library"
extends = "bookish"

[tokens]
bg = "#e6ede3"
surface = "#fbf6e9"
ink = "#20372b"
ink-2 = "#2f4c3d"
muted = "#435948"
faint = "#445748"
accent = "#285e48"
accent-ink = "#285e48"
accent-soft = "#deebe0"
rail-bg = "#dbe7d8"
chrome = "#e0eade"
rail-current-bg = "#caded0"
body = "serif"
card-space = "25px 30px"
r-lg = "9px"
`
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	prefix := brand.EnvPrefix()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMCPCommandProcess$")
	command.Env = append(os.Environ(),
		"TEST_MCP_COMMAND=1", prefix+"DATA_DIR="+filepath.Dir(fixture.Config), prefix+"TOKEN="+fixture.Agent,
		prefix+"PORT="+strconv.Itoa(fixture.Port), prefix+"LISTEN_ADDRESS=127.0.0.1")
	client := sdk.NewClient(&sdk.Implementation{Name: "theme-browser-fixture"}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: command}, nil)
	browserCheck(t, err)
	defer session.Close()
	call := func(tool string, input map[string]any) map[string]any {
		t.Helper()
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: input})
		browserCheck(t, err)
		if result.IsError {
			raw, _ := json.Marshal(result.Content)
			t.Fatalf("%s: %s", tool, raw)
		}
		data, err := json.Marshal(result.StructuredContent)
		browserCheck(t, err)
		var output map[string]any
		browserCheck(t, json.Unmarshal(data, &output))
		return output
	}
	if out := call("theme_validate", map[string]any{"toml": source}); out["valid"] != true || out["warnings"] != nil {
		t.Fatalf("sample theme validation: %+v", out)
	}
	if out := call("theme_install", map[string]any{"name": "harbor-library", "toml": source, "activate": true}); out["activated"] != true {
		t.Fatalf("sample theme installation: %+v", out)
	}
}

// publishBrowserHostKind publishes a kind as an API caller would, through the
// running server's database, so Settings lists it as a host kind.
func publishBrowserHostKind(t *testing.T, fixture onboardingBrowserFixture) {
	t.Helper()
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(filepath.Dir(fixture.Config), "board.sqlite"))
	browserCheck(t, err)
	defer db.Close()
	service, err := board.New(db, board.Settings{})
	browserCheck(t, err)
	admin, err := service.CreateToken(ctx, board.Principal{ID: "browser-host", Role: board.Administrator}, time.Time{}, 0)
	browserCheck(t, err)
	_, err = service.PublishKind(ctx, board.Bearer(admin.Secret), board.Kind{Key: "host/task", Label: "Host task",
		Purpose: "Track work the host app assigns.", Initial: "open",
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}}})
	browserCheck(t, err)
}
