package api

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

type searchResults struct {
	Results []board.SearchResult `json:"results"`
}

func TestSearchAcrossBoards(t *testing.T) {
	f := setup(t)
	admin, human := bearer(f.admin), bearer(f.human)
	post := func(boardID int, kind, subject, body string) board.Item {
		return decode[board.Item](t, f.call(t, "POST", fmt.Sprintf("/api/v1/boards/%d/items", boardID), 201,
			board.PostInput{Kind: kind, Subject: subject, Body: body}, admin).Body)
	}
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": name}, admin)
	}
	for _, id := range []int{1, 2} {
		f.call(t, "PUT", fmt.Sprintf("/api/v1/boards/%d/members/human", id), 204, map[string]any{"allowed": true}, admin)
	}
	done := post(1, "fyi", "Deploy finished", "Shipped release 3")          // 1, resolved below
	open := post(2, "decision", "Choose a DEPLOY window", "Need an answer") // 2
	post(2, "decision", "Unrelated", "mentions #1 only in prose")           // 3
	post(3, "decision", "Deploy secret plan", "")                           // 4, board the human cannot read
	f.call(t, "POST", "/api/v1/boards/1/responses", 200, map[string]any{"actions": []board.Response{
		{ItemID: done.ID, ActionID: "dismiss", ExpectedRevision: done.Revision, Action: "dismiss"},
	}}, human)
	f.call(t, "PATCH", "/api/v1/boards/2", 200, map[string]any{"title": "Beta board"}, admin)
	search := func(auth map[string]string, query string, want int) []board.SearchResult {
		return decode[searchResults](t, f.call(t, "GET", "/api/v1/search?"+query, want, nil, auth).Body).Results
	}
	ids := func(results []board.SearchResult) []int64 {
		out := []int64{}
		for _, r := range results {
			out = append(out, r.ID)
		}
		return out
	}
	same := func(got []int64, want ...int64) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	}

	// Text matches ignore case, show open items first and skip unreadable boards.
	results := search(human, "q="+url.QueryEscape("deploy"), 200)
	same(ids(results), open.ID, done.ID)
	if r := results[0]; r.BoardID != 2 || r.BoardTitle != "Beta board" || r.Resolved || r.Kind != "decision" || r.Subject != open.Subject {
		t.Fatalf("open result = %+v", r)
	}
	if r := results[1]; !r.Resolved || r.BoardTitle != "Alpha" {
		t.Fatalf("resolved result = %+v", r)
	}
	same(ids(search(human, "q=release+3", 200)), done.ID)
	// The administrator reads every board.
	same(ids(search(admin, "q=deploy", 200)), 4, 2, 1)

	// A number matches the item first, with or without #, then text mentions.
	results = search(human, "q="+url.QueryEscape("#1"), 200)
	same(ids(results), 1, 3)
	if !results[0].ExactID || results[1].ExactID {
		t.Fatalf("exact flags = %+v", results)
	}
	same(ids(search(human, "q=2", 200)), 2)
	same(ids(search(human, "q=4", 200)), []int64{}...)
	same(ids(search(human, "q=nothing-like-this", 200)), []int64{}...)
	same(ids(search(human, "q=deploy&limit=1", 200)), open.ID)

	// Archived boards stay searchable and say so.
	f.call(t, "POST", "/api/v1/boards/1/archive", 200, nil, human)
	if r := search(human, "q=release", 200); len(r) != 1 || !r[0].BoardArchived {
		t.Fatalf("archived result = %+v", r)
	}

	for _, query := range []string{"", "q=", "q=+", "q=a&q=b", "q=" + strings.Repeat("a", 201), "q=x&limit=0x", "q=x&limit=51", "q=x&limit=-1"} {
		f.call(t, "GET", "/api/v1/search?"+query, 400, nil, human)
	}
	f.call(t, "GET", "/api/v1/search?q=deploy", 401, nil, nil)
}
