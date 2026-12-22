//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

func TestDecideInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	f.enableCustomKind(t)
	agent := f.httpMCP(t)
	input := decision("Stale browser decision")
	input["body"] = "- **Nothing to note (7):**\n  - [App installs per location per month](https://sketch.thanx.com/frames/app-installs-per-location-per-month?tab=review&variant=main&v=1.0b), 1.0b"
	options := input["fields"].(args)["options"].(board.Options)
	options.Options[0].Summary = "**[Rollout guide](https://example.test/rollout(v2))**"
	input["fields"].(args)["options"] = options
	stale := call[board.Item](t, agent, "board_post", input)
	accepted := call[board.Item](t, agent, "board_post", decision("Accepted browser decision"))
	custom := call[board.Item](t, agent, "board_post", args{
		"kind": "trial/check", "subject": "Browser custom kind",
		"body":   "<img src=x onerror=alert(1)> javascript:alert(1)",
		"fields": args{"detail": "**Review required**"},
	})
	runBrowser(t, f, "decide.cjs", args{
		"launch": f.reviewURL(t).String(), "responsePath": f.boardPath + "/responses",
		"agent": f.agent, "admin": f.admin, "stale": stale, "accepted": accepted, "custom": custom,
	})
	page := call[answers](t, agent, "board_answers", args{"board_id": f.boardID})
	if len(page.Notices) != 1 || len(page.Notices[0].Feedback) != 1 ||
		page.Notices[0].Feedback[0].ItemID != accepted.ID {
		t.Fatalf("browser retry did not yield exactly one answer: %+v", page.Notices)
	}
}

func requireChromium(t *testing.T) {
	t.Helper()
	prefix := brand.EnvPrefix()
	if os.Getenv(prefix+"E2E_BROWSER") != "1" {
		t.Skipf("set %sE2E_BROWSER=1 with Playwright and Chromium available", prefix)
	}
}

func TestDecideIntegrationInChromium(t *testing.T) {
	requireChromium(t)
	proxy := httptest.NewUnstartedServer(nil)
	t.Cleanup(proxy.Close)
	_, port, err := net.SplitHostPort(proxy.Listener.Addr().String())
	check(t, err)
	origin := "https://review.example.test:" + port
	f, stop := setup(t, origin)
	// Task boards are a host option, so serve this board as an embedding host would.
	f.serveEmbedded(t, stop, &embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host:task:"})
	target, err := url.Parse(f.origin)
	check(t, err)
	proxy.Config.Handler = &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.SetXForwarded()
		r.Out.Header.Del("Authorization")
	}}
	proxy.StartTLS()
	create := func(name string, parent int64, order int, externalKey string) board.Board {
		b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{
			"name": name, "external_key": externalKey,
		}))
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"title": name + " title", "parent_board_id": parent, "sort_order": order})
		f.rest(t, f.client, "PATCH", path+"/settings", f.admin, "", 200, args{"kinds": []string{"decision", "action", "todo", "fyi", "host/task"}})
		f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
		return b
	}
	kind := board.Kind{
		Key: "host/task", Label: "Task", Purpose: "Track integrated work.", Initial: "open",
		Fields: []board.Field{
			{Key: "state", Type: board.FieldText, IntegrationOnly: true},
			{Key: "blocker", Type: board.FieldJSON, IntegrationOnly: true},
			{Key: "evidence", Type: board.FieldJSON, IntegrationOnly: true},
			{Key: "pr_url", Type: board.FieldText, IntegrationOnly: true},
			{Key: "evidence_summary", Type: board.FieldText, IntegrationOnly: true},
			{Key: "ready_to_release", Type: board.FieldBoolean, IntegrationOnly: true},
		},
		States: []board.State{{Key: "open"}, {Key: "done", Terminal: true}, {Key: "dropped", Terminal: true}},
		Transitions: []board.Transition{
			{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human, board.Integration}, Feedback: board.FeedbackTransition},
			{Key: "dropped", From: "open", To: "dropped", Roles: []board.Role{board.Human, board.Integration}, Feedback: board.FeedbackTransition},
		},
	}
	f.rest(t, f.client, "POST", "/api/v1/kinds", f.admin, "", 201, kind)
	parent := create("Parent", 0, 10, "")
	child := create("Child", parent.ID, 0, "")
	next := create("Sibling", 0, 20, "")
	hidden := create("Hidden", parent.ID, 5, "")
	solo := create("Solo", 0, -10, "host:task:12")
	post := func(owner board.Board, input args) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner.ID), f.admin, "", 201, input))
	}
	post(child, decision("Choose a rollout"))
	action := post(child, args{"kind": "action", "subject": "Monitor rollout", "fields": args{
		"blocking": false, "trigger": "Pilot deployed", "trigger_pending": true,
	}})
	for i := 0; i < 12; i++ {
		subject := fmt.Sprintf("Sibling item %02d", i)
		post(next, args{"kind": "decision", "subject": subject})
		post(next, args{"kind": "fyi", "subject": subject})
		post(next, args{"kind": "action", "subject": subject, "fields": args{"blocking": false}})
		post(next, args{"kind": "todo", "subject": subject})
		post(next, args{"kind": "host/task", "subject": subject, "fields": args{"state": "pending"}})
	}
	post(hidden, args{"kind": "fyi", "subject": "Hidden update"})
	post(solo, args{"kind": "fyi", "subject": "Solo update"})
	active := post(child, args{"kind": "host/task", "subject": "Await review", "fields": args{
		"state": "blocked", "blocker": args{"kind": "external", "detail": "Waiting on review"},
		"pr_url": "https://example.test/pull/2", "evidence": args{"pr_available": true, "pr_state": "open", "ci_state": "passing"},
		"evidence_summary": "Two checks passed",
	}})
	post(child, args{"kind": "host/task", "subject": "Ship the update", "fields": args{"state": "in_progress", "ready_to_release": true}})
	closed := post(child, args{"kind": "host/task", "subject": "Previous launch"})
	resolved := decode[struct{ Results []board.ResponseResult }](t, f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/responses", child.ID), f.human, "", 200, args{
		"actions": []args{{"item_id": closed.ID, "action": "dropped", "action_id": "close-fixture-task", "expected_revision": closed.Revision, "note": "Superseded by the pilot"}},
	}))
	if len(resolved.Results) != 1 || resolved.Results[0].Receipt == nil {
		t.Fatalf("could not close fixture task: %+v", resolved.Results)
	}
	launch := func(item int64) string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{
			"board_ids":   []int64{parent.ID, child.ID, next.ID, hidden.ID, solo.ID},
			"return_link": args{"url": "/app", "label": "Return to host"},
		})
		ticket := decode[struct{ Ticket string }](t, body).Ticket
		fragment := url.Values{"ticket": {ticket}, "board": {fmt.Sprint(child.ID)}, "item": {fmt.Sprint(item)}}
		return origin + "/decide#" + fragment.Encode()
	}
	openLaunch, finishedLaunch := launch(active.ID), launch(closed.ID)
	f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/boards/%d", hidden.ID), f.admin, "", 200, args{"hidden": true})
	runBrowser(t, f, "decide-integration.cjs", args{
		"origin": origin, "openLaunch": openLaunch, "finishedLaunch": finishedLaunch, "upstream": f.origin, "admin": f.admin,
		"parent": parent, "child": child, "sibling": next, "solo": solo, "active": active, "closed": closed, "action": action,
	})
}

// serveEmbedded stops the standalone server and serves its data directory
// through the embed package with the saved board settings.
func (f *fixture) serveEmbedded(t *testing.T, stop func(), tasks *embed.TaskBoards) {
	t.Helper()
	stop()
	cfg, err := config.LoadSaved(f.data, filepath.Join(f.data, "config.toml"))
	check(t, err)
	host, err := embed.New(t.Context(), embed.Options{DataDir: f.data, Settings: cfg.Settings(), TaskBoards: tasks})
	check(t, err)
	srv := httptest.NewServer(host)
	t.Cleanup(func() {
		srv.Close()
		_ = host.Close()
	})
	f.origin = srv.URL
}

func runBrowser(t *testing.T, f *fixture, file string, fixture args) {
	t.Helper()
	node, err := exec.LookPath("node")
	check(t, err)
	script, err := filepath.Abs(file)
	check(t, err)
	prefix := brand.EnvPrefix()
	fixture["executablePath"] = os.Getenv(prefix + "E2E_CHROMIUM")
	fixture["screenshots"] = os.Getenv(prefix + "E2E_SCREENSHOTS")
	input, err := json.Marshal(fixture)
	check(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Env = slices.Clone(f.env)
	for _, key := range []string{"NODE_PATH", "PLAYWRIGHT_BROWSERS_PATH"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdin = bytes.NewReader(input)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("headless Decide checks: %v\n%s", err, output)
	}
}

func TestDecideInteractionsInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	post := func(path string, input args) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "POST", path+"/items", f.admin, "", 201, input))
	}
	second := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201,
		args{"name": "Customer login analytics", "external_key": "host:task:7"}))
	secondPath := fmt.Sprintf("/api/v1/boards/%d", second.ID)
	f.rest(t, f.client, "PUT", secondPath+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
	post(secondPath, args{"kind": "fyi", "subject": "Second board update", "body": "The rollout dashboard is ready."})
	for n := 1; n <= 12; n++ {
		label := fmt.Sprintf("Secondary item %02d", n)
		post(secondPath, args{"kind": "decision", "subject": label})
		post(secondPath, args{"kind": "action", "subject": label, "fields": args{"blocking": false}})
		post(secondPath, args{"kind": "todo", "subject": label})
		if n < 12 {
			post(secondPath, args{"kind": "fyi", "subject": label})
		}
	}
	first := post(f.boardPath, decision("How should we roll out the new sign-in?"))
	next := post(f.boardPath, decision("When should we start the pilot?"))
	update := post(f.boardPath, args{"kind": "fyi", "subject": "Pilot feedback", "body": "Hello **bold** and plain text. The pilot is ready."})
	blocking := post(f.boardPath, args{"kind": "action", "subject": "Review the sign-in checklist", "body": "Confirm that the pilot is ready.", "fields": args{"blocking": true}})
	action := post(f.boardPath, args{"kind": "action", "subject": "Check the rollout dashboard", "fields": args{"blocking": false}})
	todo := post(f.boardPath, args{"kind": "todo", "subject": "Prepare the next pilot"})
	post(f.boardPath, args{"kind": "todo", "subject": "Collect sign-in feedback"})
	for _, item := range []board.Item{
		post(f.boardPath, args{"kind": "fyi", "subject": "Parked update"}),
		post(f.boardPath, args{"kind": "action", "subject": "Parked action", "fields": args{"blocking": false}}),
	} {
		f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/items/%d/attention", item.ID), f.admin, "", 200,
			args{"deferred": true, "expected_revision": item.Revision})
	}
	launch := func() string {
		token := decode[struct{ Ticket string }](t, f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201,
			args{"board_ids": []int64{f.boardID, second.ID}}))
		fragment := url.Values{"ticket": {token.Ticket}, "board": {fmt.Sprint(f.boardID)}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "decide-interactions.cjs", args{
		"desktopLaunch": launch(), "phoneLaunch": launch(), "narrowLaunch": launch(),
		"boardPath": f.boardPath, "admin": f.admin, "first": first, "next": next, "update": update,
		"blocking": blocking, "action": action, "todo": todo, "secondBoard": second,
	})
}

func TestSubmitShortcutInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	post := decision("")
	post["body"] = "Choose a rollout plan."
	runBrowser(t, f, "decide-shortcut.cjs", args{
		"launch": f.reviewURL(t).String(), "boardPath": f.boardPath, "admin": f.admin, "decision": post,
	})
}
