//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type args = map[string]any

type fixture struct {
	binary, project, origin, data string
	env                           []string
	client                        *http.Client
	agent, human, admin           string
	boardID                       int64
	boardPath                     string
}

func setup(t *testing.T, trustedOrigin ...string) (*fixture, func()) {
	t.Helper()
	root := t.TempDir()
	binary := filepath.Join(root, brand.Name)
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../cmd/takk")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	project, data := filepath.Join(root, "trial"), filepath.Join(root, "data")
	check(t, os.Mkdir(project, 0700))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	check(t, err)
	address := listener.Addr().(*net.TCPAddr)
	check(t, listener.Close())
	prefix := brand.EnvPrefix()
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + root, "XDG_CONFIG_HOME=" + root,
		prefix + "DATA_DIR=" + data, prefix + "PORT=" + fmt.Sprint(address.Port),
	}
	f := &fixture{binary: binary, project: project, data: data, origin: "http://" + address.String(),
		env: env, client: &http.Client{Timeout: 5 * time.Second}}
	f.cli(t, "", "init")
	raw, err := os.ReadFile(filepath.Join(data, "tokens", "trial.token"))
	check(t, err)
	f.agent = strings.TrimSpace(string(raw))
	f.human = f.cli(t, "", "token", "create", "-role", "human", "reviewer")
	f.admin = f.cli(t, "", "token", "create", "-role", "administrator", "test-admin")
	if len(trustedOrigin) > 0 {
		file, err := os.OpenFile(filepath.Join(data, "config.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		check(t, err)
		_, err = fmt.Fprintf(file, "trusted_origins = [%q]\ntrust_forwarded_headers = true\n", trustedOrigin[0])
		check(t, err)
		check(t, file.Close())
	}
	stop := f.start(t)
	res := f.rest(t, f.client, "POST", "/api/v1/boards/resolve", f.agent, "", 200, args{})
	f.boardID = decode[board.Board](t, res).ID
	f.boardPath = fmt.Sprintf("/api/v1/boards/%d", f.boardID)
	f.rest(t, f.client, "PUT", f.boardPath+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
	return f, stop
}

func (f *fixture) command(ctx context.Context, token string, arguments ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, f.binary, arguments...)
	cmd.Dir, cmd.Env = f.project, slices.Clone(f.env)
	if token != "" {
		cmd.Env = append(cmd.Env, brand.EnvPrefix()+"TOKEN="+token)
	}
	return cmd
}

func (f *fixture) cli(t *testing.T, token string, arguments ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	out, err := f.command(ctx, token, arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v", arguments[0], err)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) start(t *testing.T) func() {
	t.Helper()
	cmd := f.command(context.Background(), "", "serve")
	log, err := os.CreateTemp(t.TempDir(), "server-*.log")
	check(t, err)
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	check(t, cmd.Start())
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stop := sync.OnceFunc(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-exited:
			if err != nil {
				t.Logf("server exit: %v", err)
			}
		case <-time.After(6 * time.Second):
			_ = cmd.Process.Kill()
			<-exited
			t.Error("server did not stop after SIGTERM")
		}
	})
	t.Cleanup(stop)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(log.Name())
		check(t, err)
		// Only use the port after our own process reports a successful bind.
		if strings.Contains(string(raw), "Listening on "+f.origin+"\n") {
			f.rest(t, f.client, "GET", "/healthz", "", "", 204, nil)
			return stop
		}
		if bytes.ContainsRune(raw, '\n') {
			t.Fatalf("server failed to start: %s", raw)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("server did not report readiness")
	return stop
}

func (f *fixture) rest(t *testing.T, client *http.Client, method, path, token, csrf string, want int, input any) []byte {
	t.Helper()
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		check(t, err)
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, f.origin+path, body)
	check(t, err)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if input != nil && token == "" {
		req.Header.Set("Origin", f.origin)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if path == "/mcp" {
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	res, err := client.Do(req)
	check(t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	check(t, err)
	if res.StatusCode != want {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	return raw
}

type bearerTransport struct{ token string }

func (transport bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+transport.token)
	return http.DefaultTransport.RoundTrip(req)
}

func connect(t *testing.T, transport sdk.Transport) *sdk.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "e2e"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	check(t, err)
	t.Cleanup(func() { _ = session.Close() })
	if session.InitializeResult().ServerInfo.Name != brand.Name {
		t.Fatal("connected to an unexpected MCP server")
	}
	return session
}

func (f *fixture) httpMCP(t *testing.T) *sdk.ClientSession {
	t.Helper()
	return connect(t, &sdk.StreamableClientTransport{
		Endpoint: f.origin + "/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: bearerTransport{f.agent}, Timeout: 5 * time.Second},
	})
}

func call[T any](t *testing.T, session *sdk.ClientSession, tool string, input args) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: input})
	check(t, err)
	if result.IsError || result.StructuredContent == nil {
		raw, _ := json.Marshal(result.Content)
		t.Fatalf("%s failed: %s", tool, raw)
	}
	raw, err := json.Marshal(result.StructuredContent)
	check(t, err)
	return decode[T](t, raw)
}

func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	check(t, json.Unmarshal(raw, &value))
	return value
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func decision(subject string) args {
	return args{"kind": "decision", "subject": subject, "body": "Choose a rollout plan.", "fields": args{"options": board.Options{
		Options:     []board.Option{{ID: "gradual", Label: "Gradual"}, {ID: "immediate", Label: "Immediate"}},
		Recommended: "gradual", Reason: "Limit the impact.",
	}}}
}

func (f *fixture) enableCustomKind(t *testing.T) {
	t.Helper()
	kind := board.Kind{
		Key: "trial/check", Label: "Trial check", Purpose: "Records a trial check.",
		Initial: "open", Fields: []board.Field{
			{Key: "detail", Label: "Detail", Type: board.FieldText, Required: true},
			{Key: "evidence", Label: "Evidence", Type: board.FieldText, IntegrationOnly: true},
		},
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "confirm", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}},
	}
	f.rest(t, f.client, "POST", "/api/v1/kinds", f.admin, "", 201, kind)
	f.rest(t, f.client, "PATCH", f.boardPath+"/settings", f.admin, "", 200, args{"kinds": []string{
		"decision", "fyi", "action", "todo", kind.Key,
	}})
}

func (f *fixture) reviewURL(t *testing.T) *url.URL {
	t.Helper()
	launch, err := url.Parse(f.cli(t, f.human, "decide", fmt.Sprint(f.boardID)))
	check(t, err)
	if launch.Path != "/decide" || launch.Scheme+"://"+launch.Host != f.origin || !strings.HasPrefix(launch.Fragment, "ticket=") {
		t.Fatal("decide did not produce a scoped launch URL for the test server")
	}
	return launch
}

type answers struct {
	board.EventPage
	Notices []board.Notice `json:"notices"`
}

func TestStandaloneWorkflow(t *testing.T) {
	f, stop := setup(t)
	root, err := f.client.Get(f.origin + "/?board=" + fmt.Sprint(f.boardID))
	check(t, err)
	shell, err := io.ReadAll(root.Body)
	_ = root.Body.Close()
	check(t, err)
	if want := fmt.Sprintf("%s/decide?board=%d", f.origin, f.boardID); root.StatusCode != http.StatusOK || root.Request.URL.String() != want || !bytes.Contains(shell, []byte(`/decide/app.js`)) {
		t.Fatalf("origin root returned %d at %s, want the Decide shell at %s", root.StatusCode, root.Request.URL, want)
	}
	f.rest(t, f.client, "GET", f.boardPath+"/items", "", "", http.StatusUnauthorized, nil)
	stream := f.httpMCP(t)
	proxy := connect(t, &sdk.CommandTransport{Command: f.command(context.Background(), "", "mcp")})
	httpItem := call[board.Item](t, stream, "board_post", decision("Deploy via HTTP"))
	stdioItem := call[board.Item](t, proxy, "board_post", decision("Deploy via stdio"))
	f.enableCustomKind(t)
	for _, input := range []args{
		{"kind": "fyi", "subject": "Trial started", "body": "The board is ready."},
		{"kind": "action", "subject": "Check the build", "body": "Confirm the build passed.", "fields": args{"blocking": true}},
		{"kind": "todo", "subject": "Record trial results", "body": "Write down what happened."},
		{"kind": "trial/check", "subject": "Verify the custom kind", "body": "Review the result.", "fields": args{"detail": "All checks ran"}},
	} {
		item := call[board.Item](t, proxy, "board_post", input)
		wantVersion := 1
		switch item.Kind {
		case "fyi", "action":
			wantVersion = 2
		case "todo":
			wantVersion = 3
		}
		if item.Kind != input["kind"] || item.BoardID != f.boardID || item.KindVersion != wantVersion {
			t.Fatalf("post returned wrong kind, board or version: %+v", item)
		}
	}
	itemPath := fmt.Sprintf("/api/v1/items/%d", httpItem.ID)
	f.rest(t, f.client, "PATCH", itemPath, f.agent, "", 200, args{"expected_revision": httpItem.Revision, "subject": "Revised HTTP decision"})
	f.rest(t, f.client, "PATCH", itemPath, f.agent, "", 409, args{"expected_revision": httpItem.Revision, "subject": "Stale edit"})
	snapshot := call[board.Snapshot](t, stream, "board_list", args{"board_id": f.boardID})
	if len(snapshot.Items) != 6 || snapshot.Cursor == "" || len(snapshot.Counts.ByKind) != 5 {
		t.Fatalf("unexpected open snapshot: %+v", snapshot)
	}

	launch := f.reviewURL(t)
	f.rest(t, f.client, "GET", launch.RequestURI(), "", "", 200, nil)
	ticket, err := url.ParseQuery(launch.Fragment)
	check(t, err)
	jar, err := cookiejar.New(nil)
	check(t, err)
	browser := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	exchange := args{"ticket": ticket.Get("ticket")}
	session := decode[struct {
		CSRF       string
		CanRespond bool `json:"can_respond"`
	}](t, f.rest(t, browser, "POST", "/api/v1/human-sessions", "", "", 201, exchange))
	apiURL := launch.ResolveReference(&url.URL{Path: f.boardPath})
	if session.CSRF == "" || !session.CanRespond || len(jar.Cookies(apiURL)) != 1 {
		t.Fatal("review cookie or writable session missing")
	}
	f.rest(t, f.client, "POST", "/api/v1/human-sessions", "", "", 401, exchange)
	batch := args{"actions": []board.Response{
		{ActionID: "stale", ItemID: httpItem.ID, ExpectedRevision: httpItem.Revision, Action: "answer", Choice: "gradual"},
		{ActionID: "approved", ItemID: stdioItem.ID, ExpectedRevision: stdioItem.Revision, Action: "answer", Choice: "gradual", Note: "Proceed slowly."},
	}}
	responsePath := f.boardPath + "/responses"
	f.rest(t, browser, "POST", responsePath, "", "", 403, batch)
	results := decode[struct{ Results []board.ResponseResult }](t,
		f.rest(t, browser, "POST", responsePath, "", session.CSRF, 200, batch)).Results
	if len(results) != 2 || results[0].Outcome != "conflict" || results[1].Receipt == nil ||
		results[1].Receipt.Choice != "gradual" || !results[1].Receipt.Item.Terminal {
		t.Fatalf("unexpected mixed response: %+v", results)
	}
	// Simulate a lost response by submitting the very same action IDs again.
	retry := decode[struct{ Results []board.ResponseResult }](t,
		f.rest(t, browser, "POST", responsePath, "", session.CSRF, 200, batch)).Results
	if len(retry) != 2 || retry[1].Receipt == nil || !retry[1].Receipt.At.Equal(results[1].Receipt.At) {
		t.Fatalf("retry did not recover the original receipt: %+v", retry)
	}

	pulled := call[answers](t, proxy, "board_answers", args{"board_id": f.boardID, "cursor": snapshot.Cursor})
	if len(pulled.Notices) != 1 || len(pulled.Events) != 1 || pulled.Cursor == snapshot.Cursor {
		t.Fatalf("expected one answer and one event: %+v", pulled)
	}
	notice := pulled.Notices[0]
	if len(notice.Feedback) != 1 || notice.Feedback[0].ItemID != stdioItem.ID || notice.Feedback[0].ActionID != "approved" {
		t.Fatalf("unexpected feedback: %+v", notice.Feedback)
	}
	receipt := call[board.Receipt](t, stream, "board_receipt", args{"board_id": f.boardID,
		"action_id": notice.Feedback[0].ActionID, "principal_id": notice.Feedback[0].PrincipalID})
	if receipt.Note != "Proceed slowly." || receipt.Choice != "gradual" {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}
	ack := call[struct{ Acknowledged int }](t, proxy, "board_acknowledge", args{"board_id": f.boardID, "notice_ids": []int64{notice.ID}})
	if ack.Acknowledged != 1 {
		t.Fatalf("new acknowledgments = %d, want 1", ack.Acknowledged)
	}
	assertDelivered := func(session *sdk.ClientSession) {
		t.Helper()
		page := call[answers](t, session, "board_answers", args{"board_id": f.boardID, "cursor": pulled.Cursor})
		if len(page.Notices) != 0 || len(page.Events) != 0 || page.Resnapshot {
			t.Fatalf("answer replayed after acknowledgment: %+v", page)
		}
	}
	assertDelivered(stream)

	stop()
	f.start(t)
	assertDelivered(f.httpMCP(t))
	persisted := decode[board.Item](t, f.rest(t, f.client, "GET", fmt.Sprintf("/api/v1/items/%d", stdioItem.ID), f.agent, "", 200, nil))
	if !persisted.Terminal || persisted.Choice != "gradual" || persisted.Revision <= stdioItem.Revision {
		t.Fatalf("restart lost the answer: %+v", persisted)
	}

	revoked := f.cli(t, "", "token", "create", "-role", "agent", "-project", "trial", "-session", "revoked", "revoked-agent")
	tokenID := tokenIDFor(t, f.cli(t, "", "token", "list"), "revoked-agent")
	f.rest(t, f.client, "GET", f.boardPath+"/items", revoked, "", 200, nil)
	f.cli(t, "", "token", "revoke", tokenID)
	f.rest(t, f.client, "GET", f.boardPath+"/items", revoked, "", 401, nil)
	f.rest(t, f.client, "POST", "/mcp", revoked, "", 401, args{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
}

func tokenIDFor(t *testing.T, output, principal string) string {
	t.Helper()
	lines := bufio.NewScanner(strings.NewReader(output))
	for lines.Scan() {
		fields := strings.Split(lines.Text(), "\t")
		if len(fields) >= 2 && fields[1] == principal {
			return fields[0]
		}
	}
	t.Fatalf("token list did not include principal %q", principal)
	return ""
}
