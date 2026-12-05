package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

func TestQuickstartSkillLauncher(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("PATH", root)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(root, ".codex"))
	t.Setenv("FAKE_BIN", root)
	launcher, err := filepath.Abs(filepath.Join(pluginDir, "scripts/board-cli.sh"))
	if err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		cmd := exec.CommandContext(t.Context(), launcher, "quickstart", "--no-browser")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := run(); err == nil || !strings.Contains(out, "Install Go from https://go.dev/dl/") {
		t.Fatalf("missing Go: %q (%v)", out, err)
	}
	fakeCLI := "#!/bin/sh\nprintf '%s\\n' \"$*\"\n"
	fakeGo := `#!/bin/sh
case "$*" in
    'env GOBIN') printf '%s\n' "$FAKE_BIN" ;;
    'install github.com/argus-foundry/` + brand.Name + `/cmd/` + brand.Name + `@latest') printf '%s\n' installed ;;
    *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "go"), []byte(fakeGo), 0700); err != nil {
		t.Fatal(err)
	}
	// The install fixture places the resulting binary outside of PATH, as
	// happens when an operator has not added GOBIN to their shell.
	dir := filepath.Join(root, "go-bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_BIN", dir)
	if err := os.WriteFile(filepath.Join(dir, brand.Name), []byte(fakeCLI), 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil || out != "installed\nquickstart --no-browser" {
		t.Fatalf("Go install: %q (%v)", out, err)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Name), []byte(fakeCLI), 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil || out != "quickstart --no-browser" {
		t.Fatalf("binary on PATH: %q (%v)", out, err)
	}
}

func TestInstalledPluginFindsCheckoutCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv(brand.EnvPrefix()+"DATA_DIR", "")
	t.Setenv("PATH", "/usr/bin:/bin")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(dir, "checkout with spaces", "bin")
	if err := os.MkdirAll(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(binDir, brand.Name)
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" \"$PWD\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "cli-path"), []byte(binary+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	launcher, err := filepath.Abs(filepath.Join(pluginDir, "scripts/board-cli.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), launcher, "mcp")
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd.Dir = project
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "mcp\n"+project+"\n" {
		t.Fatalf("launch from uninitialized project: %s (%v)", out, err)
	}
	cmd = exec.CommandContext(t.Context(), launcher, "open")
	cmd.Dir = project
	out, err = cmd.CombinedOutput()
	if err != nil || string(out) != "open\n"+project+"\n" {
		t.Fatalf("open through the recorded CLI path: %s (%v)", out, err)
	}
}

func TestOfferClaude(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("PATH", home)
	cfg := config.Config{DataDir: "/demo/data", Port: 7337}
	marker := filepath.Join(home, "commands")
	t.Setenv("CLAUDE_MARKER", marker)
	const install = "plugin install takk --marketplace argus-foundry/takk --scope user"
	checkout := filepath.Join(home, "checkout")
	manifestDir := filepath.Join(checkout, "plugin", ".claude-plugin")
	if err := os.MkdirAll(manifestDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manifestDir, "plugin.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(install bool) string {
		var out bytes.Buffer
		offerClaude(t.Context(), cfg, checkout, filepath.Join(checkout, "bin"), install, &out)
		return out.String()
	}
	if got := run(false); !strings.Contains(got, "Claude Code CLI unavailable") {
		t.Fatalf("missing CLI guidance: %q", got)
	}
	fake := `#!/bin/sh
printf '%s\n' "$*" >> "$CLAUDE_MARKER"
case "$*" in
    'plugin list --json') printf '%s\n' '[]' ;;
    'plugin install takk --marketplace argus-foundry/takk --scope user') ;;
    *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(home, "claude"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	transcript := run(false)
	if !strings.Contains(transcript, "  claude "+install+"\n") || !strings.Contains(transcript, "claude --plugin-dir") {
		t.Fatalf("missing installation guidance: %q", transcript)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("default ran Claude: %v", err)
	}
	if got := run(true); !strings.Contains(got, "Claude Code plugin installed.") {
		t.Fatalf("explicit install failed: %q", got)
	}
	commands, err := os.ReadFile(marker)
	if want := "plugin list --json\n" + install + "\n"; err != nil || string(commands) != want {
		t.Fatalf("accepted offer commands = %q, want %q (%v)", commands, want, err)
	}
}
