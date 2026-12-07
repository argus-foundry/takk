//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
)

func TestQuickstart(t *testing.T) {
	root := t.TempDir()
	source, err := filepath.Abs("..")
	check(t, err)
	checkout := filepath.Join(root, "checkout")
	check(t, os.Mkdir(checkout, 0700))
	for _, name := range []string{"go.mod", "go.sum", "quickstart.sh", "start.sh"} {
		raw, err := os.ReadFile(filepath.Join(source, name))
		check(t, err)
		check(t, os.WriteFile(filepath.Join(checkout, name), raw, 0700))
	}
	for _, name := range []string{"stop.sh", "uninstall.sh", "open.sh"} {
		target, err := os.Readlink(filepath.Join(source, name))
		check(t, err)
		check(t, os.Symlink(target, filepath.Join(checkout, name)))
	}
	for _, name := range []string{"client", "cmd", "docs", "embed", "internal", "plugin"} {
		check(t, os.CopyFS(filepath.Join(checkout, name), os.DirFS(filepath.Join(source, name))))
	}
	home, data, fakeBin := filepath.Join(root, "home"), filepath.Join(root, "data"), filepath.Join(root, "bin")
	claudeDir := filepath.Join(home, "claude-profile")
	check(t, os.Mkdir(home, 0700))
	check(t, os.Mkdir(fakeBin, 0700))
	marker := filepath.Join(root, "claude-commands")
	check(t, os.WriteFile(filepath.Join(fakeBin, "claude"), []byte(`#!/bin/sh
printf '%s\n' "$*" >> "$CLAUDE_MARKER"
case "$*" in
    'plugin list --json')
        if [ -f "$HOME/installed" ]; then
            printf '%s\n' '[{"id":"takk@takk","scope":"user","enabled":true}]'
        else
            printf '%s\n' '[]'
        fi
        ;;
    'plugin install takk --marketplace argus-foundry/takk --scope user')
        : > "$HOME/installed"
        ;;
    'plugin uninstall takk@takk --scope user')
        rm -f "$HOME/installed"
        ;;
    *) exit 2 ;;
esac
`), 0700))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	check(t, err)
	address := listener.Addr().(*net.TCPAddr)
	check(t, listener.Close())
	f := &fixture{
		binary: filepath.Join(checkout, "bin", brand.Name), project: checkout,
		origin: "http://" + address.String(), client: &http.Client{Timeout: time.Second},
		env: []string{"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home,
			"XDG_CONFIG_HOME=" + home, "CLAUDE_CONFIG_DIR=" + claudeDir,
			"CODEX_HOME=" + filepath.Join(home, ".codex"), brand.EnvPrefix() + "PORT=" + fmt.Sprint(address.Port), "CLAUDE_MARKER=" + marker},
	}
	dataFlag := "--data-dir=" + data
	t.Cleanup(func() {
		if _, err := os.Stat(f.binary); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = f.command(ctx, "", "stop", dataFlag).Run()
		}
	})
	// Use the developer's existing Go caches with a temporary application home.
	cacheEnv := exec.CommandContext(t.Context(), "go", "env", "GOCACHE", "GOMODCACHE")
	cachePaths, err := cacheEnv.Output()
	check(t, err)
	caches := strings.Split(strings.TrimSpace(string(cachePaths)), "\n")
	f.env = append(f.env, "GOCACHE="+caches[0], "GOMODCACHE="+caches[1])
	run := func(command string, arguments ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, command, arguments...)
		cmd.Dir, cmd.Env = checkout, f.env
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", command, err, output)
		}
		return string(output)
	}
	openLink := func(output string) (*url.URL, string) {
		t.Helper()
		for _, line := range strings.Split(output, "\n") {
			_, value, ok := strings.Cut(line, "Review link: ")
			if ok {
				link, err := url.Parse(value)
				check(t, err)
				fragment, err := url.ParseQuery(link.Fragment)
				check(t, err)
				if link.Path != "/decide" || link.Host != net.JoinHostPort(brand.LocalHost(), fmt.Sprint(address.Port)) || len(fragment.Get("ticket")) != 43 {
					t.Fatal("invalid review link")
				}
				return link, fragment.Get("ticket")
			}
		}
		t.Fatal("review URL missing")
		return nil, ""
	}
	first := run("./quickstart.sh", "--no-browser", dataFlag)
	canonicalBinary, err := filepath.EvalSymlinks(f.binary)
	check(t, err)
	f.binary = canonicalBinary
	recovery := "'" + canonicalBinary + "' quickstart --no-demo --no-browser"
	if !strings.Contains(first, recovery) {
		t.Error("quickstart did not give a recovery command that works without the CLI on PATH")
	}
	localGuide := filepath.Join(filepath.Dir(filepath.Dir(canonicalBinary)), "docs", "codex.md")
	if !strings.Contains(first, "Codex setup: "+localGuide) {
		t.Error("checkout quickstart did not point to the existing local Codex guide")
	}
	link, ticket := openLink(first)
	t.Logf("Quickstart transcript\n%s", strings.ReplaceAll(first, ticket, "[one-use ticket redacted]"))
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("default ran a Claude command")
	}
	f.rest(t, f.client, "GET", "/healthz", "", "", 204, nil)
	jar, err := cookiejar.New(nil)
	check(t, err)
	browser := &http.Client{Jar: jar, Timeout: time.Second}
	session := decode[board.HumanSession](t, f.rest(t, browser, "POST", "/api/v1/human-sessions", "", "", 201, args{"ticket": ticket}))
	if !session.CanRespond {
		t.Fatal("quickstart reviewer cannot respond")
	}
	roster := decode[struct{ Boards []board.Board }](t, f.rest(t, browser, "GET", "/api/v1/boards", "", "", 200, nil))
	demoPath := ""
	for _, b := range roster.Boards {
		if b.Mode == "demo" {
			demoPath = fmt.Sprintf("/api/v1/boards/%d", b.ID)
		}
	}
	if demoPath == "" {
		t.Fatal("demo board missing from review session")
	}
	items := func() []board.Item {
		return decode[struct{ Items []board.Item }](t, f.rest(t, browser, "GET", demoPath+"/items", "", "", 200, nil)).Items
	}
	firstItems := items()
	var kinds []string
	var sampleDecision board.Item
	for _, item := range firstItems {
		kinds = append(kinds, item.Kind)
		if item.Kind == "decision" {
			sampleDecision = item
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"action", "decision", "fyi", "todo"}) {
		t.Fatalf("unexpected demo kinds: %v", kinds)
	}
	credentials, err := filepath.Glob(filepath.Join(data, "tokens", "*.token"))
	check(t, err)
	if len(credentials) != 1 {
		t.Fatal("expected one project credential")
	}
	credentialPath := credentials[0]
	credential, err := os.ReadFile(credentialPath)
	check(t, err)
	for _, private := range []string{credentialPath, filepath.Join(data, "local", "reviewer.token"),
		filepath.Join(data, "cli-path"), filepath.Join(data, "server.pid"), filepath.Join(data, "server.log")} {
		mode, err := os.Stat(private)
		check(t, err)
		if mode.Mode().Perm() != 0600 {
			t.Fatalf("insecure permissions on %s", filepath.Base(private))
		}
	}
	reviewer, err := os.ReadFile(filepath.Join(data, "local", "reviewer.token"))
	check(t, err)
	if strings.Contains(first, strings.TrimSpace(string(credential))) || strings.Contains(first, strings.TrimSpace(string(reviewer))) {
		t.Fatal("quickstart printed a durable credential")
	}
	status := run(f.binary, "status", dataFlag)
	reviewOrigin := link.Scheme + "://" + link.Host
	if !strings.Contains(status, reviewOrigin) || !strings.Contains(status, recovery) {
		t.Errorf("status did not print the browser origin and checkout recovery command: %s", status)
	}
	second := run(f.binary, "quickstart", "--yes", "--no-browser", "--install-plugin", dataFlag)
	claudeSettings := filepath.Join(claudeDir, "settings.json")
	if _, err := os.Stat(claudeSettings); !os.IsNotExist(err) {
		t.Fatalf("headless install changed permissions without consent: %v", err)
	}
	if installed := strings.Index(second, "Claude Code plugin installed."); installed < 0 || installed > strings.Index(second, "Review link: ") {
		t.Fatal("quickstart did not wait for optional plugin installation before printing the review link")
	}
	again, fresh := openLink(second)
	after, err := os.ReadFile(credentialPath)
	check(t, err)
	if fresh == ticket || again.Query().Get("board") != link.Query().Get("board") ||
		string(after) != string(credential) || len(items()) != len(firstItems) || run(f.binary, "status", dataFlag) != status {
		t.Fatal("second setup did not reuse the server, board and credentials with a new ticket")
	}
	const install = "plugin install takk --marketplace argus-foundry/takk --scope user"
	for _, snippet := range []string{"claude " + install, "claude --plugin-dir", "claude plugin uninstall takk@takk --scope user"} {
		if !strings.Contains(second, snippet) {
			t.Errorf("plugin guidance missing %q", snippet)
		}
	}
	third := run(f.binary, "quickstart", "--yes", "--no-browser", "--install-plugin", dataFlag)
	if !strings.Contains(third, "already installed") {
		t.Error("quickstart did not report the existing plugin")
	}
	commands, err := os.ReadFile(marker)
	check(t, err)
	if want := "plugin list --json\n" + install + "\nplugin list --json\n"; string(commands) != want {
		t.Fatalf("Claude commands = %q, want %q", commands, want)
	}
	answer := args{"actions": []board.Response{{ActionID: "try-demo", ItemID: sampleDecision.ID,
		ExpectedRevision: sampleDecision.Revision, Action: "answer", Choice: "gradual"}}}
	results := decode[struct{ Results []board.ResponseResult }](t,
		f.rest(t, browser, "POST", demoPath+"/responses", "", session.CSRF, 200, answer)).Results
	if len(results) != 1 || results[0].Receipt == nil || results[0].Receipt.Choice != "gradual" {
		t.Fatal("sample recommendation was not actionable")
	}
	run(f.binary, "demo", "--reset", dataFlag)
	f.rest(t, browser, "GET", demoPath+"/items", "", "", 403, nil)
	f.rest(t, browser, "POST", "/api/v1/human-sessions", "", "", 201, args{"ticket": fresh})
	f.rest(t, browser, "GET", demoPath+"/items", "", "", 403, nil)
	projectOutput := run(f.binary, "quickstart", "--yes", "--no-browser", "--no-demo", "--offer-claude-permissions", dataFlag)
	if !strings.Contains(projectOutput, "Board tool permission: awaiting your choice.") {
		t.Fatal("quickstart did not offer board tool permission to the skill")
	}
	const originalSettings = `{"theme":"dark","permissions":{"ask":["Bash(curl:*)"],"allow":["Read"]}}`
	check(t, os.WriteFile(claudeSettings, []byte(originalSettings), 0600))
	run(f.binary, "claude-permissions", "allow")
	settings, err := os.ReadFile(claudeSettings)
	check(t, err)
	const rule = "mcp__plugin_takk_takk__*"
	if !strings.Contains(string(settings), rule) || !strings.Contains(string(settings), "Bash(curl:*)") {
		t.Fatal("skill consent did not add just the board tool permission")
	}
	projectLink, projectTicket := openLink(projectOutput)
	if projectLink.Query().Get("board") == link.Query().Get("board") {
		t.Fatal("demo and project share a board")
	}
	f.rest(t, browser, "POST", "/api/v1/human-sessions", "", "", 201, args{"ticket": projectTicket})
	f.env = append(f.env, brand.EnvPrefix()+"DATA_DIR="+data)
	_, localTicket := openLink("Review link: " + run(f.binary, "decide", projectLink.Query().Get("board")))
	f.rest(t, browser, "POST", "/api/v1/human-sessions", "", "", 201, args{"ticket": localTicket})
	standaloneDir := filepath.Join(root, "installed", "bin")
	check(t, os.MkdirAll(standaloneDir, 0700))
	standalone := filepath.Join(standaloneDir, brand.Name)
	binary, err := os.ReadFile(f.binary)
	check(t, err)
	check(t, os.WriteFile(standalone, binary, 0700))
	installedOutput := run(standalone, "quickstart", "--no-demo", "--no-browser", dataFlag)
	if strings.Contains(installedOutput, "--plugin-dir") || !strings.Contains(installedOutput, "claude "+install) ||
		!strings.Contains(installedOutput, "Codex setup: https://github.com/argus-foundry/takk/blob/main/docs/codex.md") {
		t.Fatal("standalone quickstart did not print usable client setup guidance")
	}
	run(f.binary, "stop", dataFlag)
	if response, err := f.client.Get(f.origin + "/healthz"); err == nil {
		response.Body.Close()
		t.Fatal("server still answering after stop")
	}
	if output := run(f.binary, "status", dataFlag); !strings.Contains(output, "stopped") {
		t.Fatal("status did not report shutdown")
	}
	for range 2 {
		if output := run("./start.sh", dataFlag); !strings.Contains(output, reviewOrigin) || !strings.Contains(output, recovery) {
			t.Fatalf("start did not print the local URL and fresh link command: %s", output)
		}
	}
	if output := run("./open.sh", "--print", dataFlag); !strings.HasPrefix(output, reviewOrigin+"/decide") {
		t.Fatalf("open.sh did not print a review link: %s", output)
	}
	for range 2 {
		run("./stop.sh", dataFlag)
	}
	imposter, err := net.Listen("tcp4", address.String())
	check(t, err)
	unrelated := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("quickstart sent a credential to an unrelated listener")
		}
		w.WriteHeader(http.StatusNoContent)
	})}
	defer unrelated.Close()
	go func() { _ = unrelated.Serve(imposter) }()
	cmd := f.command(t.Context(), "", "quickstart", "--yes", "--no-browser", dataFlag)
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "server exited during startup") {
		t.Fatalf("quickstart did not report the occupied port: %v\n%s", err, output)
	}
	f.rest(t, f.client, "GET", "/healthz", "", "", 204, nil)
	check(t, unrelated.Close())
	run("./start.sh", dataFlag)
	f.env = slices.DeleteFunc(f.env, func(entry string) bool { return strings.HasPrefix(entry, "CLAUDE_CONFIG_DIR=") })
	for range 2 {
		run("./uninstall.sh", dataFlag)
	}
	settings, err = os.ReadFile(claudeSettings)
	check(t, err)
	if !reflect.DeepEqual(decode[args](t, settings), decode[args](t, []byte(originalSettings))) {
		t.Fatal("uninstall did not restore the original Claude tool permissions")
	}
	for _, path := range []string{f.binary, filepath.Join(home, "installed")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("uninstall left %s: %v", path, err)
		}
	}
	for _, name := range []string{"board.sqlite", "config.toml"} {
		_, err := os.Stat(filepath.Join(data, name))
		check(t, err)
	}
	// The permission receipt lives in the product folder whatever the data
	// directory, and uninstall removes it; nothing is left in the Claude Code
	// folder.
	leftovers, err := filepath.Glob(filepath.Join(claudeDir, "."+brand.Name+"-mcp-permission*"))
	check(t, err)
	receipts, err := os.ReadDir(filepath.Join(home, "."+brand.Name, "claude-permissions"))
	if len(leftovers) != 0 || (err == nil && len(receipts) != 0) {
		t.Fatalf("permission receipt left behind: %q %v", leftovers, receipts)
	}
}
