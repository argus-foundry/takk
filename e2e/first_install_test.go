//go:build e2e

package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
)

// TestFirstInstallInClaudeCode installs the plugin into an empty home with a
// real Claude Code, then runs one session that does quickstart and posts to
// the board. The Anthropic API and the release download are local stand-ins.
// Set <PREFIX>E2E_CLAUDE=1 to run it; it needs the claude CLI.
func TestFirstInstallInClaudeCode(t *testing.T) {
	prefix := brand.EnvPrefix()
	if os.Getenv(prefix+"E2E_CLAUDE") != "1" {
		t.Skip("set " + prefix + "E2E_CLAUDE=1 to run against the Claude Code CLI")
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Name, Version string }
	raw, err := os.ReadFile(filepath.Join(repo, "plugin/.claude-plugin/plugin.json"))
	if err == nil {
		err = json.Unmarshal(raw, &manifest)
	}
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	home, bin, release, project := filepath.Join(root, "home"), filepath.Join(root, "bin"),
		filepath.Join(root, "release"), filepath.Join(root, "project")
	config := filepath.Join(home, ".claude")
	for _, dir := range []string{config, bin, release, project} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	command := func(dir string, env []string, name string, arg ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, arg...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(arg, " "), err, out)
		}
		return string(out)
	}

	// The release this plugin version would download, built from this tree.
	asset := fmt.Sprintf("%s-%s-%s", brand.Name, runtime.GOOS, runtime.GOARCH)
	command(repo, os.Environ(), "go", "build", "-ldflags", "-X github.com/argus-foundry/takk/embed.Version=v"+manifest.Version,
		"-o", filepath.Join(release, asset), "./cmd/"+brand.Name)
	binary, err := os.ReadFile(filepath.Join(release, asset))
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(release, "checksums.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256(binary), asset))
	write(filepath.Join(bin, "curl"), `#!/bin/sh
out=
while [ $# -gt 1 ]; do
    if [ "$1" = -o ]; then out=$2; shift; fi
    shift
done
cat "`+release+`/${1##*/}" > "$out"
`)
	if err := os.Symlink(claude, filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}

	api := &scriptedAPI{tool: fmt.Sprintf("mcp__plugin_%s_%s__board_post", manifest.Name, brand.Name)}
	server := httptest.NewServer(api)
	defer server.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	// Nothing from the host environment, so no real home or credential leaks in.
	env := []string{
		"HOME=" + home, "CLAUDE_CONFIG_DIR=" + config, "TMPDIR=" + root,
		"PATH=" + bin + ":/usr/bin:/bin:/usr/sbin:/sbin",
		fmt.Sprintf("%sPORT=%d", prefix, port),
		"ANTHROPIC_BASE_URL=" + server.URL, "ANTHROPIC_API_KEY=sk-ant-stand-in",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1",
		"ENABLE_TOOL_SEARCH=false", "MCP_CONNECTION_NONBLOCKING=0",
	}
	command(project, env, claude, "plugin", "marketplace", "add", repo)
	command(project, env, claude, "plugin", "install", manifest.Name+"@"+brand.Name)
	installs, err := filepath.Glob(filepath.Join(config, "plugins/cache/*/*/*/scripts/board-cli.sh"))
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(repo, "plugin/scripts/board-cli.sh")
	if len(installs) == 1 {
		launcher = installs[0]
	}
	managed := filepath.Join(home, "."+brand.Name, "bin", brand.Name)
	if _, err := os.Stat(managed); !os.IsNotExist(err) {
		t.Fatalf("installing the plugin already provided a CLI: %v", err)
	}
	api.quickstart = fmt.Sprintf("%q quickstart --no-browser --offer-service=false", launcher)
	t.Cleanup(func() {
		cmd := exec.Command(managed, "stop")
		cmd.Env = env
		_ = cmd.Run()
	})

	out := command(project, env, claude, "-p", "Set up the board, then post to it.",
		"--allowedTools", "Bash,"+api.tool)

	api.mu.Lock()
	defer api.mu.Unlock()
	if !api.offeredAtStart {
		t.Fatalf("the session started without %s; tools offered: %q\nclaude said: %s", api.tool, api.tools, out)
	}
	if len(api.results) != 2 {
		t.Fatalf("tool results = %q\nclaude said: %s", api.results, out)
	}
	if posted := api.results[1]; strings.Contains(posted, `"is_error":true`) || !strings.Contains(posted, "First install") {
		t.Fatalf("the board tool failed in the same session: %s\nquickstart: %s", posted, api.results[0])
	}
}

// scriptedAPI plays the model: run quickstart, post one item, stop.
type scriptedAPI struct {
	tool, quickstart string

	mu             sync.Mutex
	offeredAtStart bool
	tools          []string
	results        []string // tool_result blocks, in order
}

func (a *scriptedAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Tools    []struct{ Name string }
		Messages []struct{ Content json.RawMessage }
	}
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || json.Unmarshal(body, &request) != nil {
		http.NotFound(w, r)
		return
	}
	var names, results []string
	for _, tool := range request.Tools {
		names = append(names, tool.Name)
	}
	for _, message := range request.Messages {
		var blocks []json.RawMessage
		_ = json.Unmarshal(message.Content, &blocks)
		for _, block := range blocks {
			var kind struct{ Type string }
			if json.Unmarshal(block, &kind) == nil && kind.Type == "tool_result" {
				results = append(results, string(block))
			}
		}
	}
	content := map[string]any{"type": "text", "text": "Done."}
	a.mu.Lock()
	// Requests without Bash are side calls, such as naming the session.
	if slices.Contains(names, "Bash") {
		a.results = results
		switch len(results) {
		case 0:
			a.tools, a.offeredAtStart = names, slices.Contains(names, a.tool)
			content = toolUse("toolu_1", "Bash", map[string]any{"command": a.quickstart})
		case 1:
			content = toolUse("toolu_2", a.tool, map[string]any{"kind": "fyi", "subject": "First install", "body": "Posted from the setup session."})
		}
	}
	a.mu.Unlock()
	writeStream(w, content)
}

func toolUse(id, name string, input map[string]any) map[string]any {
	return map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}
}

// writeStream sends one content block as a streamed Messages API reply.
func writeStream(w http.ResponseWriter, content map[string]any) {
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(event string, data map[string]any) {
		data["type"] = event
		encoded, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, encoded)
	}
	usage := map[string]any{"input_tokens": 1, "output_tokens": 1}
	send("message_start", map[string]any{"message": map[string]any{"id": "msg_1", "type": "message", "role": "assistant",
		"model": "stand-in", "content": []any{}, "stop_reason": nil, "usage": usage}})
	start, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": content["text"]}, "end_turn"
	if content["type"] == "tool_use" {
		input, _ := json.Marshal(content["input"])
		start = map[string]any{"type": "tool_use", "id": content["id"], "name": content["name"], "input": map[string]any{}}
		delta, stop = map[string]any{"type": "input_json_delta", "partial_json": string(input)}, "tool_use"
	}
	send("content_block_start", map[string]any{"index": 0, "content_block": start})
	send("content_block_delta", map[string]any{"index": 0, "delta": delta})
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": usage})
	send("message_stop", map[string]any{})
}
