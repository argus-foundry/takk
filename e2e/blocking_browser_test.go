//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideBlocking covers the blocker markers in the board list, the board
// header, the tabs and the phone board picker.
func TestDecideBlocking(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, _ := setup(t)
				for key, quiet := range map[string]bool{"local/check": false, "local/note": true} {
					f.rest(t, f.client, "POST", "/api/v1/kinds", f.admin, "", 201, board.Kind{
						Key: key, Label: key, Purpose: "Test kind.", Initial: "open", Quiet: quiet,
						Fields:      []board.Field{{Key: "blocking", Label: "Blocking", Type: board.FieldBoolean}},
						States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
						Transitions: []board.Transition{{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}},
					})
				}
				var ids []int64
				create := func(name string) board.Board {
					b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": name}))
					path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
					f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"sort_order": len(ids)})
					f.rest(t, f.client, "PATCH", path+"/settings", f.admin, "", 200,
						args{"kinds": []string{"decision", "fyi", "action", "todo", "local/check", "local/note"}})
					f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
					ids = append(ids, b.ID)
					return b
				}
				post := func(owner board.Board, kind, subject string, blocking bool) int64 {
					input := args{"kind": kind, "subject": subject}
					if kind != "decision" {
						input["fields"] = args{"blocking": blocking}
					}
					return decode[board.Item](t, f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner.ID), f.admin, "", 201, input)).ID
				}
				calm := create("Calm work")
				post(calm, "decision", "Pick a name", false)
				post(calm, "action", "Read the draft", false)
				stuck := create("Stuck release")
				post(stuck, "decision", "Pick a region", false)
				// Blockers are posted last, so their place at the top is not their age.
				plain := []int64{post(stuck, "action", "Tidy the logs", false), post(stuck, "action", "Rename the job", false),
					post(stuck, "action", "Archive the reports", false), post(stuck, "action", "Label the servers", false)}
				blockers := []int64{post(stuck, "action", "Grant deploy access", true), post(stuck, "action", "Approve the purchase", true)}
				custom := create("Custom checks")
				note := post(custom, "local/note", "Quiet note", true)
				check := post(custom, "local/check", "Sign the form", true)

				body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": ids})
				fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
				runBrowser(t, f, "blocking.cjs", args{
					"launch": f.origin + "/decide#" + fragment.Encode(), "browser": browser, "width": width,
					"admin": f.admin, "human": f.human,
					"calm": calm.ID, "stuck": stuck.ID, "custom": custom.ID,
					"plain": plain, "blockers": blockers, "check": check, "note": note,
				})
			})
		}
	}
}
