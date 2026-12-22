package api

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/store"
	"github.com/argus-foundry/takk/internal/theme"
)

// The product site's "try the board" demo runs the real Decide page from
// docs/site/demo with a fake in-browser server. TestSiteDemo rebuilds every
// generated file there from this package's embedded page and from responses
// captured from a real service, and fails when the checked-in copy is stale.
// Refresh it with: make site-demo
var updateSiteDemo = flag.Bool("update-site-demo", false, "rewrite docs/site/demo from the current Decide page")

const siteDemoDir = "../../docs/site/demo"

// The page assets the demo copies, by their path under /decide.
var siteDemoAssets = []string{"app.js", "markup.js", "changes.js", "transport.js", "theme.js", "local-paths.js", "style.css", "local-paths.css", "themes.css"}

// Demo content. The visitor marks the action done on the first board and
// answers the decision on the second, choosing one of these two themes.
var siteDemoThemes = []struct{ ID, Label, Summary, Upside, Downside string }{
	{"terminal", "Terminal", "Green text on black, like an old monitor", "Easy on the eyes in a dark room", "Less colour to tell the item types apart"},
	{"springtime", "Springtime", "Pale pastels with a purple heading", "Bright and friendly in daylight", "Glare at night"},
}

func TestSiteDemo(t *testing.T) {
	files := map[string][]byte{}
	page, assets := siteDemoPage(t)
	files["decide.html"] = page
	for name, body := range assets {
		files[name] = body
	}
	fixtures := map[string]any{}
	for _, choice := range siteDemoThemes {
		captured := siteDemoCapture(t, choice.ID)
		for name, value := range captured {
			if existing, ok := fixtures[name]; ok {
				if !bytes.Equal(must(json.Marshal(existing)), must(json.Marshal(value))) {
					t.Fatalf("fixture %s differs between runs", name)
				}
				continue
			}
			fixtures[name] = value
		}
	}
	files["fixtures.js"] = siteDemoScript(fixtures)

	if *updateSiteDemo {
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(siteDemoDir, name), body, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for name, body := range files {
		current, err := os.ReadFile(filepath.Join(siteDemoDir, name))
		if err != nil || !bytes.Equal(current, body) {
			t.Errorf("docs/site/demo/%s is out of date with the Decide page; run make site-demo", name)
		}
	}
	for _, name := range []string{"demo.js", "demo.css"} {
		if _, err := os.Stat(filepath.Join(siteDemoDir, name)); err != nil {
			t.Errorf("docs/site/demo/%s is missing", name)
		}
	}
}

// siteDemoPage serves Decide exactly as the product does and rewrites only
// what a static copy needs: relative asset paths and the demo's own scripts.
func siteDemoPage(t *testing.T) ([]byte, map[string][]byte) {
	t.Helper()
	mux := http.NewServeMux()
	mountDecide(mux, config.ThemePreference{Default: "prism"}, TaskBoards{}, "")
	get := func(path string) []byte {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:7337"+path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, w.Code)
		}
		return w.Body.Bytes()
	}
	assets := map[string][]byte{}
	for _, name := range siteDemoAssets {
		assets[name] = get(decidePath + "/" + name)
	}
	html := string(get(decidePath))
	replace := func(old, new string) {
		if !strings.Contains(html, old) {
			t.Fatalf("decide.html no longer contains %q; update the site demo generator", old)
		}
		html = strings.Replace(html, old, new, 1)
	}
	replace(`<link rel="stylesheet" href="/decide/custom-themes.css">`+"\n", "")
	replace(`<link rel="stylesheet" href="/decide/style.css">`, `<link rel="stylesheet" href="/decide/style.css">`+"\n"+`<link rel="stylesheet" href="demo.css">`)
	replace(`<title>Decide</title>`, `<title>Decide demo</title><meta name="robots" content="noindex">`)
	replace(`<script src="/decide/local-paths.js"></script>`, `<script src="fixtures.js"></script>`+"\n"+`<script src="demo.js"></script>`+"\n"+`<script src="/decide/local-paths.js"></script>`)
	html = strings.ReplaceAll(html, `"/decide/`, `"`)
	if strings.Contains(html, "{{") || strings.Contains(html, `"/`) {
		t.Fatalf("decide.html still has a placeholder or an absolute path:\n%s", html)
	}
	return []byte(html), assets
}

// siteDemoCapture records what the Decide page and the two agents receive
// from a real service across the demo's flow, for one decision choice.
func siteDemoCapture(t *testing.T, choice string) map[string]any {
	t.Helper()
	ctx := context.Background()
	db := must(store.Open(ctx, filepath.Join(t.TempDir(), "board.sqlite")))
	t.Cleanup(func() { db.Close() })
	service := must(board.New(db, board.Settings{Namespace: "demo", Mode: board.ProjectMode, AllowOverride: true}))
	admin := must(service.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0))
	human := must(service.CreateToken(ctx, board.Principal{ID: "you", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0))
	agentGrants := board.GrantRead | board.GrantPost | board.GrantUpdate | board.GrantInbox | board.GrantCreateBoard
	agents := []string{
		must(service.CreateToken(ctx, board.Principal{ID: "setup-agent", Role: board.Agent, Session: "setup", Project: "setup", Grants: agentGrants}, time.Time{}, 0)).Secret,
		must(service.CreateToken(ctx, board.Principal{ID: "appearance-agent", Role: board.Agent, Session: "appearance", Project: "appearance", Grants: agentGrants}, time.Time{}, 0)).Secret,
	}
	mux := http.NewServeMux()
	Mount(mux, service)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	jar := must(cookiejar.New(nil))
	browser := &http.Client{Jar: jar}
	var csrf string

	call := func(client *http.Client, method, path, token string, input any, want int) any {
		t.Helper()
		var body io.Reader
		if input != nil {
			body = bytes.NewReader(must(json.Marshal(input)))
		}
		req := must(http.NewRequest(method, server.URL+prefix+path, body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		} else {
			req.Header.Set("Origin", server.URL)
			if csrf != "" {
				req.Header.Set("X-CSRF-Token", csrf)
			}
		}
		res := must(client.Do(req))
		defer res.Body.Close()
		raw := must(io.ReadAll(res.Body))
		if res.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, res.StatusCode, want, raw)
		}
		if res.StatusCode == http.StatusNoContent {
			return nil
		}
		var out any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return out
	}
	field := func(v any, key string) any { return v.(map[string]any)[key] }

	titles := []string{"Setup", "Appearance"}
	var boards []int64
	for n, agent := range agents {
		b := call(http.DefaultClient, "POST", "/boards/resolve", agent, map[string]any{}, 200)
		id := int64(field(b, "id").(float64))
		boards = append(boards, id)
		call(http.DefaultClient, "PATCH", fmt.Sprintf("/boards/%d", id), admin.Secret, map[string]any{"title": titles[n]}, 200)
		call(http.DefaultClient, "PUT", fmt.Sprintf("/boards/%d/members/you", id), admin.Secret, map[string]any{"allowed": true}, 204)
	}
	options := []map[string]string{}
	for _, o := range siteDemoThemes {
		options = append(options, map[string]string{"id": o.ID, "label": o.Label, "summary": o.Summary, "upside": o.Upside, "downside": o.Downside})
	}
	action := call(http.DefaultClient, "POST", fmt.Sprintf("/boards/%d/items", boards[0]), agents[0], map[string]any{
		"kind": "action", "subject": "Mark the setup task as complete",
		"body":   "The board is installed and this agent can post to it. Mark this done to tell the agent you have seen it.",
		"fields": map[string]any{"blocking": true},
	}, 201)
	decision := call(http.DefaultClient, "POST", fmt.Sprintf("/boards/%d/items", boards[1]), agents[1], map[string]any{
		"kind": "decision", "subject": "Which theme should your board use?",
		"body": "Pick a look for this board. I will switch it as soon as you answer.",
		"fields": map[string]any{"options": map[string]any{
			"options": options, "recommended": "terminal", "reason": "It matches the terminal you already work in.",
		}},
	}, 201)

	ticket := field(call(http.DefaultClient, "POST", "/human-tickets", human.Secret, map[string]any{"board_ids": boards}, 201), "ticket")
	call(browser, "POST", "/human-sessions", "", map[string]any{"ticket": ticket}, 201)
	session := call(browser, "GET", "/human-sessions/current", "", nil, 200)
	csrf = field(session, "csrf").(string)

	fixtures := map[string]any{"session": session, "boards": call(browser, "GET", "/boards?limit=100&after_id=0", "", nil, 200)}
	snapshot := func(name string) {
		for n, id := range boards {
			base := fmt.Sprintf("/boards/%d/items?include_deferred=true&include_definitions=true&limit=100&after_id=0", id)
			fixtures[fmt.Sprintf("items/%d/%s", n+1, name)] = call(browser, "GET", base, "", nil, 200)
			fixtures[fmt.Sprintf("items/%d/%s/history", n+1, name)] = call(browser, "GET", base+"&include_closed=true", "", nil, 200)
		}
	}
	snapshot("open")
	fixtures["events"] = call(browser, "GET", fmt.Sprintf("/events?board_id=%d&cursor=%s&wait_ms=0", boards[0], field(fixtures["items/1/open"], "cursor")), "", nil, 200)

	respond := func(n int, item any, input map[string]any) any {
		input["item_id"] = field(item, "id")
		input["expected_revision"] = field(item, "revision")
		return call(browser, "POST", fmt.Sprintf("/boards/%d/responses", boards[n]), "", map[string]any{"actions": []any{input}}, 200)
	}
	fixtures["responses/1"] = respond(0, action, map[string]any{"action": "done", "action_id": "demo-done"})
	fixtures["responses/2/"+choice] = respond(1, decision, map[string]any{"action": "answer", "choice": choice, "action_id": "demo-answer"})
	snapshot("closed")
	for n, id := range boards {
		key := fmt.Sprint(n + 1)
		if n == 1 {
			key += "/" + choice
			fixtures["items/2/closed/"+choice] = fixtures["items/2/closed"]
			fixtures["items/2/closed/"+choice+"/history"] = fixtures["items/2/closed/history"]
		}
		fixtures["inbox/"+key] = call(http.DefaultClient, "GET", fmt.Sprintf("/inbox?board_id=%d", id), agents[n], nil, 200)
	}
	delete(fixtures, "items/2/closed")
	delete(fixtures, "items/2/closed/history")
	fixtures["receipt/2/"+choice] = call(http.DefaultClient, "GET", fmt.Sprintf("/boards/%d/receipts/demo-answer?author=you", boards[1]), agents[1], nil, 200)

	// The agent switches the theme with the theme_install MCP tool: a theme
	// that extends the chosen built-in, activated. Record what the store
	// returns for it; the tool adds activated once the preference is saved.
	for _, o := range siteDemoThemes {
		input := map[string]any{"name": "board-" + o.ID, "toml": fmt.Sprintf("name = %q\nextends = %q\n", o.Label+" board", o.ID), "activate": true}
		installed, err := theme.Store{DataDir: t.TempDir()}.Install(input["name"].(string), input["toml"].(string), false)
		if err != nil || installed.Extends != o.ID {
			t.Fatalf("install the %s theme: %+v, %v", o.ID, installed, err)
		}
		var output any
		if err := json.Unmarshal(must(json.Marshal(map[string]any{"theme": installed, "activated": true})), &output); err != nil {
			t.Fatal(err)
		}
		fixtures["theme/"+o.ID] = map[string]any{"input": input, "output": output}
	}
	return siteDemoNormalize(fixtures).(map[string]any)
}

var siteDemoTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$`)

// siteDemoNormalize makes a capture deterministic. Each timestamp becomes a
// whole number of seconds after 2000-01-01 in the order the service wrote
// them; the demo shifts them to the visitor's clock. Expiry times move far
// ahead, and the session's CSRF token becomes a fixed value.
func siteDemoNormalize(v any) any {
	var times []string
	var collect func(any)
	collect = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, value := range v {
				collect(value)
			}
		case []any:
			for _, value := range v {
				collect(value)
			}
		case string:
			if siteDemoTime.MatchString(v) {
				times = append(times, v)
			}
		}
	}
	collect(v)
	parsed := func(s string) time.Time { return must(time.Parse(time.RFC3339Nano, s)) }
	sort.Slice(times, func(i, j int) bool { return parsed(times[i]).Before(parsed(times[j])) })
	times = slices.CompactFunc(times, func(a, b string) bool { return parsed(a).Equal(parsed(b)) })
	base := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	rank := func(s string) string {
		i := slices.IndexFunc(times, func(x string) bool { return parsed(x).Equal(parsed(s)) })
		return base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
	}
	var walk func(key string, v any) any
	walk = func(key string, v any) any {
		switch v := v.(type) {
		case map[string]any:
			for k, value := range v {
				v[k] = walk(k, value)
			}
		case []any:
			for i, value := range v {
				v[i] = walk(key, value)
			}
		case string:
			switch {
			case key == "csrf":
				return "demo"
			case siteDemoTime.MatchString(v) && strings.HasPrefix(key, "expires"):
				return "2100-01-01T00:00:00Z"
			case siteDemoTime.MatchString(v):
				return rank(v)
			}
		}
		return v
	}
	return walk("", v)
}

func siteDemoScript(fixtures map[string]any) []byte {
	var out bytes.Buffer
	out.WriteString("// Generated by TestSiteDemo in internal/api from a real service. Do not edit; run make site-demo.\n")
	out.WriteString("globalThis.DemoFixtures = ")
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(fixtures); err != nil {
		panic(err)
	}
	trimmed := bytes.TrimRight(out.Bytes(), "\n")
	return append(trimmed, ";\n"...)
}
