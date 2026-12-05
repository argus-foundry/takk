package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/store"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

type fixture struct {
	service             *board.Service
	mux                 *http.ServeMux
	admin, agent, human string
}

func setup(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	db := must(store.Open(ctx, filepath.Join(t.TempDir(), "board.sqlite")))
	t.Cleanup(func() { db.Close() })
	s := must(board.New(db, board.Settings{Namespace: "test", Mode: board.ProjectMode, AllowOverride: true}))
	admin := must(s.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0))
	agent := must(s.CreateToken(ctx, board.Principal{ID: "agent", Role: board.Agent, Session: "thread", Project: "project", Grants: board.GrantRead | board.GrantPost | board.GrantUpdate | board.GrantInbox | board.GrantCreateBoard}, time.Time{}, 0))
	human := must(s.CreateToken(ctx, board.Principal{ID: "human", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0))
	mux := http.NewServeMux()
	Mount(mux, s)
	return fixture{s, mux, admin.Secret, agent.Secret, human.Secret}
}

func (f fixture) call(t *testing.T, method, path string, want int, payload any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:7337"+path, bytes.NewReader(must(json.Marshal(payload))))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing no-store on %s", path)
	}
	return w
}

func bearer(secret string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + secret}
}

func decode[T any](t *testing.T, r io.Reader) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(r).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRESTWorkflow(t *testing.T) {
	f := setup(t)
	agent, admin, human := bearer(f.agent), bearer(f.admin), bearer(f.human)
	f.call(t, "GET", "/api/v1/boards", 401, nil, nil)
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "GET", "/api/v1/boards/1/items", 403, nil, human)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	f.call(t, "POST", "/api/v1/kinds", 403, board.Kind{}, agent)
	f.call(t, "GET", "/api/v1/boards/1/kinds", 200, nil, agent)
	f.call(t, "POST", "/api/v1/boards/1/items", 201, board.PostInput{Kind: "decision", Subject: "First"}, agent)
	f.call(t, "POST", "/api/v1/boards/1/items", 201, board.PostInput{Kind: "decision", Subject: "Second"}, agent)
	first := decode[board.Snapshot](t, f.call(t, "GET", "/api/v1/boards/1/items?kind=decision&limit=1", 200, nil, agent).Body)
	if first.Counts.Open != 2 || first.NextID != 1 || len(first.Items) != 1 || first.Cursor == "" {
		t.Fatalf("first snapshot = %+v", first)
	}
	second := decode[board.Snapshot](t, f.call(t, "GET", "/api/v1/boards/1/items?kind=decision&limit=1&after_id=1", 200, nil, agent).Body)
	if second.NextID != 0 || len(second.Items) != 1 || second.Items[0].ID != 2 {
		t.Fatalf("second snapshot = %+v", second)
	}
	f.call(t, "PATCH", "/api/v1/items/1", 200, map[string]any{"expected_revision": 1, "subject": "Edited"}, agent)
	f.call(t, "PATCH", "/api/v1/items/1", 409, map[string]any{"expected_revision": 1, "subject": "Stale"}, agent)
	item := decode[board.Item](t, f.call(t, "GET", "/api/v1/items/1", 200, nil, agent).Body)
	if item.Revision != 2 || item.Subject != "Edited" {
		t.Fatalf("item = %+v", item)
	}
	actions := []board.Response{
		{ActionID: "stale", ItemID: 1, ExpectedRevision: 1, Action: "answer", Note: "Stale"},
		{ActionID: "valid", ItemID: 2, ExpectedRevision: 1, Action: "answer", Note: "Answer"},
	}
	submit := func() []board.ResponseResult {
		return decode[struct{ Results []board.ResponseResult }](t, f.call(t, "POST", "/api/v1/boards/1/responses", 200, map[string]any{"actions": actions}, human).Body).Results
	}
	results := submit()
	retry := submit()
	if len(results) != 2 || len(retry) != 2 || results[0].Outcome != "conflict" || results[1].Receipt == nil || retry[1].Receipt == nil || !results[1].Receipt.At.Equal(retry[1].Receipt.At) {
		t.Fatalf("results = %+v, retry = %+v", results, retry)
	}
	f.call(t, "GET", "/api/v1/boards/1/receipts/valid?author=human", 200, nil, agent)
	inbox := decode[struct{ Notices []board.Notice }](t, f.call(t, "GET", "/api/v1/inbox?board_id=1", 200, nil, agent).Body)
	if len(inbox.Notices) != 1 {
		t.Fatalf("inbox = %+v", inbox)
	}
	f.call(t, "POST", "/api/v1/inbox/ack", 200, map[string]any{"board_id": 1, "notice_ids": []int64{inbox.Notices[0].ID}}, agent)
	path := "/api/v1/events?board_id=1&limit=1&cursor="
	page := decode[board.EventPage](t, f.call(t, "GET", path+first.Cursor, 200, nil, agent).Body)
	event := decode[board.EventPage](t, f.call(t, "GET", path+page.Cursor+"&wait_ms=10", 200, nil, agent).Body)
	if len(page.Events) != 1 || len(event.Events) != 1 || !page.More || event.More || page.Events[0].ID >= event.Events[0].ID {
		t.Fatalf("replay = %+v, %+v", page, event)
	}
	if err := f.service.PruneEvents(context.Background(), event.Cursor); err != nil {
		t.Fatal(err)
	}
	gap := decode[board.EventPage](t, f.call(t, "GET", path+first.Cursor, 200, nil, agent).Body)
	if !gap.Resnapshot {
		t.Fatalf("gap = %+v", gap)
	}
}

func TestDecideSession(t *testing.T) {
	f := setup(t)
	admin, human := bearer(f.admin), bearer(f.human)
	for _, name := range []string{"One", "Two", "Three"} {
		f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": name}, admin)
	}
	for _, id := range []string{"1", "2", "3"} {
		f.call(t, "PUT", "/api/v1/boards/"+id+"/members/human", 204, map[string]any{"allowed": true}, admin)
	}
	f.call(t, "POST", "/api/v1/boards/1/items", 201, board.PostInput{Kind: "fyi", Subject: "Read me"}, admin)
	ticket := decode[struct{ Ticket string }](t, f.call(t, "POST", "/api/v1/human-tickets", 201, map[string]any{"board_ids": []int64{1, 2}}, human).Body)
	if ticket.Ticket == "" {
		t.Fatal("empty ticket")
	}
	origin := map[string]string{"Origin": "http://127.0.0.1:7337"}
	f.call(t, "POST", "/api/v1/human-sessions", 403, ticket, map[string]string{"Origin": "https://elsewhere.example"})
	w := f.call(t, "POST", "/api/v1/human-sessions", 201, map[string]any{"ticket": ticket.Ticket}, origin)
	cookies := w.Result().Cookies()
	session := decode[struct {
		CSRF       string
		CanRespond bool `json:"can_respond"`
	}](t, w.Body)
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || session.CSRF == "" || !session.CanRespond {
		t.Fatalf("unsafe session cookie or missing CSRF")
	}
	f.call(t, "POST", "/api/v1/human-sessions", 401, map[string]any{"ticket": ticket.Ticket}, origin)
	cookie := map[string]string{"Cookie": cookies[0].Name + "=" + cookies[0].Value}
	snapshot := decode[board.Snapshot](t, f.call(t, "GET", "/api/v1/boards/1/items?include_definitions=true", 200, nil, cookie).Body)
	if len(snapshot.Definitions) != 1 || snapshot.Definitions[0].Key != "fyi" || snapshot.Definitions[0].Version != snapshot.Items[0].KindVersion {
		t.Fatalf("pinned definitions = %+v", snapshot.Definitions)
	}
	f.call(t, "GET", "/api/v1/boards/2/items", 200, nil, cookie)
	f.call(t, "GET", "/api/v1/boards/3/items", 403, nil, cookie)
	f.call(t, "GET", "/api/v1/inbox?board_id=1", 401, nil, cookie)
	f.call(t, "GET", "/api/v1/boards/1/items", 401, nil, bearer(cookies[0].Value))
	read := map[string]any{"expected_revision": 1, "read": true}
	f.call(t, "PATCH", "/api/v1/items/1/attention", 403, read, cookie)
	cookie["Origin"] = origin["Origin"]
	cookie["X-CSRF-Token"] = session.CSRF
	f.call(t, "PATCH", "/api/v1/items/1/attention", 200, read, cookie)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": false}, admin)
	f.call(t, "GET", "/api/v1/boards/1/items", 403, nil, cookie)
	f.call(t, "GET", "/api/v1/boards/2/items", 200, nil, cookie)
}

func TestReviewCredentialRevocation(t *testing.T) {
	f := setup(t)
	admin := bearer(f.admin)
	f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": "Review"}, admin)
	for _, user := range []string{"human", "readonly"} {
		if user == "readonly" {
			must(f.service.CreateToken(context.Background(), board.Principal{ID: user, Role: board.Human, Grants: board.GrantRead}, time.Time{}, 0))
		}
		f.call(t, "PUT", "/api/v1/boards/1/members/"+user, 204, map[string]any{"allowed": true}, admin)
	}
	type ticket struct {
		Ticket string `json:"ticket"`
	}
	mint := func(token map[string]string, principal string) ticket {
		return decode[ticket](t, f.call(t, "POST", "/api/v1/human-tickets", 201, map[string]any{
			"board_ids": []int64{1}, "principal_id": principal,
		}, token).Body)
	}
	origin := map[string]string{"Origin": "http://127.0.0.1:7337"}
	exchange := func(input ticket) map[string]string {
		res := f.call(t, "POST", "/api/v1/human-sessions", 201, input, origin)
		meta := decode[board.HumanSession](t, res.Body)
		cookie := res.Result().Cookies()[0]
		return map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "Origin": origin["Origin"], "X-CSRF-Token": meta.CSRF}
	}
	readOnly := exchange(mint(admin, "readonly"))
	f.call(t, "GET", "/api/v1/boards/1/items", 200, nil, readOnly)
	f.call(t, "POST", "/api/v1/boards/1/responses", 403, map[string]any{"actions": []board.Response{{}}}, readOnly)
	live := exchange(mint(bearer(f.human), ""))
	pending := mint(bearer(f.human), "")
	for _, tok := range must(f.service.Tokens(context.Background())) {
		if tok.PrincipalID == "human" {
			if err := f.service.RevokeToken(context.Background(), tok.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.call(t, "GET", "/api/v1/boards/1/items", 401, nil, live)
	f.call(t, "POST", "/api/v1/human-sessions", 401, pending, origin)
}

func TestHostedDecideTicketRequiresSameHTTPSOrigin(t *testing.T) {
	f := setup(t)
	admin := bearer(f.admin)
	f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": "Hosted"}, admin)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	type ticket struct {
		Ticket string `json:"ticket"`
	}
	for _, tc := range []struct {
		target, origin string
		status         int
		secure         bool
	}{
		{"http://boards.example", "http://boards.example", 403, false},
		{"https://boards.example", "https://elsewhere.example", 403, false},
		{"https://boards.example", "https://boards.example", 201, true},
		{"http://" + brand.DomainHost, "https://" + brand.DomainHost, 201, true},
		{"http://" + brand.DomainHost, "http://" + brand.DomainHost, 403, false},
		{"http://" + brand.LocalHost() + ":7337", "http://" + brand.LocalHost() + ":7337", 201, false},
		{"http://127.0.0.1:7337", "http://127.0.0.1:7337", 201, false},
	} {
		tk := decode[ticket](t, f.call(t, "POST", "/api/v1/human-tickets", 201,
			map[string]any{"board_ids": []int64{1}}, bearer(f.human)).Body)
		payload, err := json.Marshal(tk)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", tc.target+"/api/v1/human-sessions", bytes.NewReader(payload))
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("exchange for %s from %s: got %d, want %d", tc.target, tc.origin, w.Code, tc.status)
		}
		if tc.status == 201 {
			if cookies := w.Result().Cookies(); len(cookies) != 1 || cookies[0].Secure != tc.secure {
				t.Fatalf("incorrect Secure cookie for %s", tc.target)
			}
		}
	}
}

func TestEventLongPollWakesAfterWrite(t *testing.T) {
	f := setup(t)
	agent := bearer(f.agent)
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	snap := decode[board.Snapshot](t, f.call(t, "GET", "/api/v1/boards/1/items", 200, nil, agent).Body)
	req := httptest.NewRequest("GET", "/api/v1/events?board_id=1&wait_ms=3000&cursor="+snap.Cursor, nil)
	req.Header.Set("Authorization", agent["Authorization"])
	ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
	defer cancel()
	waiter := make(chan *httptest.ResponseRecorder, 1)
	started := make(chan struct{})
	go func() {
		resp := httptest.NewRecorder()
		close(started)
		f.mux.ServeHTTP(resp, req.WithContext(ctx))
		waiter <- resp
	}()
	<-started
	select {
	case resp := <-waiter:
		t.Fatalf("long poll ended before write: %d %s", resp.Code, resp.Body)
	case <-time.After(40 * time.Millisecond):
	}
	f.call(t, "POST", "/api/v1/boards/1/items", 201, board.PostInput{Kind: "fyi", Subject: "Wake the poll"}, agent)
	select {
	case resp := <-waiter:
		page := decode[board.EventPage](t, resp.Body)
		if resp.Code != 200 || len(page.Events) != 1 || page.Events[0].Operation != "posted" || page.Cursor == snap.Cursor {
			t.Fatalf("long poll page = %d %+v", resp.Code, page)
		}
	case <-ctx.Done():
		t.Fatal("long poll did not return the new event")
	}
}

func TestEmbeddedDecideAssets(t *testing.T) {
	f := setup(t)
	for path, marker := range map[string]string{"/decide": "Decide", "/decide/app.js": "replaceState", "/decide/markup.js": "noopener noreferrer", "/decide/style.css": "@media"} {
		w := f.call(t, "GET", path, 200, nil, nil)
		if !bytes.Contains(w.Body.Bytes(), []byte(marker)) {
			t.Fatalf("%s missing %q", path, marker)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("%s missing CSP", path)
		}
	}
}

func TestDecideRedirects(t *testing.T) {
	f := setup(t)
	for _, tc := range []struct{ method, path, location string }{
		{http.MethodGet, "/", "/decide"},
		{http.MethodHead, "/?board=2&item=7&filter=a%2Fb+z", "/decide?board=2&item=7&filter=a%2Fb+z"},
		{http.MethodGet, "/?next=//example.org/%23example", "/decide?next=//example.org/%23example"},
		{http.MethodGet, "/decide/", "/decide"},
		{http.MethodHead, "/decide/?board=2", "/decide?board=2"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := f.call(t, tc.method, tc.path, http.StatusFound, nil, map[string]string{
				"Authorization": "Bearer bearer-secret",
				"Cookie":        sessionCookie + "=session-secret",
			})
			if got := w.Header().Get("Location"); got != tc.location {
				t.Errorf("Location = %q, want %q", got, tc.location)
			}
			if w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Set-Cookie") != "" {
				t.Errorf("unexpected redirect headers: %v", w.Header())
			}
			if w.Body.Len() != 0 {
				t.Errorf("expected an empty redirect body, got %q", w.Body)
			}
		})
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/", http.StatusMethodNotAllowed},
		{http.MethodPost, "/decide/", http.StatusMethodNotAllowed},
		{http.MethodGet, "/unknown", http.StatusNotFound},
		{http.MethodGet, "/decide/unknown", http.StatusNotFound},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Location") != "" {
			t.Errorf("%s %s = %d with Location %q, want %d without a redirect", tc.method, tc.path, w.Code, w.Header().Get("Location"), tc.status)
		}
	}
}

func TestBoardSettingsFollowDefault(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	admin := bearer(f.admin)
	created := decode[board.Board](t, f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": "Team"}, admin).Body)
	path := "/api/v1/boards/" + strconv.FormatInt(created.ID, 10) + "/settings"
	read := func() map[string]any {
		return decode[map[string]any](t, f.call(t, "GET", path, 200, nil, admin).Body)
	}
	if got := read(); got["follows_default"] != true {
		t.Fatalf("new board: %v", got)
	}

	pinned := decode[map[string]any](t, f.call(t, "PATCH", path, 200, map[string]any{"kinds": []string{"fyi"}}, admin).Body)
	if pinned["follows_default"] != false || len(pinned["kinds"].([]any)) != 1 {
		t.Fatalf("pin response: %v", pinned)
	}
	if got := read(); got["follows_default"] != false {
		t.Fatalf("pinned read: %v", got)
	}

	// Ambiguous bodies are refused and leave the board pinned.
	for _, body := range []map[string]any{
		{}, {"kinds": nil}, {"follows_default": false},
		{"kinds": []string{"fyi"}, "follows_default": true},
	} {
		f.call(t, "PATCH", path, 400, body, admin)
	}
	if got := read(); got["follows_default"] != false {
		t.Fatalf("a refused patch changed the board: %v", got)
	}

	must(f.service.CreateSettingsKind(ctx, board.KindDraft{Key: "local/later", Label: "Later", Guidance: "Later."}))
	reset := decode[map[string]any](t, f.call(t, "PATCH", path, 200, map[string]any{"follows_default": true}, admin).Body)
	if reset["follows_default"] != true || !slices.Contains(reset["kinds"].([]any), any("local/later")) {
		t.Fatalf("reset response: %v", reset)
	}
	if got := read(); got["follows_default"] != true || !slices.Contains(got["kinds"].([]any), any("local/later")) {
		t.Fatalf("reset read: %v", got)
	}
	f.call(t, "PATCH", path, 403, map[string]any{"follows_default": true}, bearer(f.agent))
}
