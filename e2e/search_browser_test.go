//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideSearchInChromium covers the header search: a number and a text
// query find items on boards other than the selected one, resolved items
// included, and Enter, the arrow keys and Escape work at desktop and phone width.
func TestDecideSearchInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	create := func(name string, order int) board.Board {
		b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": name}))
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"sort_order": order})
		f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
		return b
	}
	post := func(boardID int64, kind, subject, body string) board.Item {
		path := fmt.Sprintf("/api/v1/boards/%d/items", boardID)
		return decode[board.Item](t, f.rest(t, f.client, "POST", path, f.admin, "", 201, args{"kind": kind, "subject": subject, "body": body}))
	}
	f.rest(t, f.client, "PATCH", f.boardPath, f.admin, "", 200, args{"sort_order": 0})
	post(f.boardID, "decision", "Home board question", "")
	other := create("Billing", 1)
	target := post(other.ID, "decision", "Pick a deployment window", "")
	finished := post(other.ID, "fyi", "Notes shipped", "Read the [deployment notes](https://example.test/deployment).")
	f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/responses", other.ID), f.human, "", 200, args{"actions": []args{
		{"item_id": finished.ID, "action_id": "dismiss", "expected_revision": finished.Revision, "action": "dismiss"},
	}})
	launch := func() string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": []int64{f.boardID, other.ID}})
		return f.origin + "/decide#" + url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}.Encode()
	}
	runBrowser(t, f, "decide-search.cjs", args{"desktop": launch(), "phone": launch(), "target": target, "finished": finished, "other": other})
}
