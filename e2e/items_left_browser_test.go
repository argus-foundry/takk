//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideItemsLeft covers the header's "items left": only what waits on the
// person, never todos, the host's tasks, quiet kinds or deferred items.
func TestDecideItemsLeft(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, stop := setup(t)
				// Task boards are a host option, so serve this board as an embedding host would.
				f.serveEmbedded(t, stop, &embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host:task:"})
				for key, quiet := range map[string]bool{"host/task": false, "local/check": false, "local/note": true} {
					f.rest(t, f.client, "POST", "/api/v1/kinds", f.admin, "", 201, board.Kind{
						Key: key, Label: key, Purpose: "Test kind.", Initial: "open", Quiet: quiet,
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
						args{"kinds": []string{"decision", "fyi", "action", "todo", "host/task", "local/check", "local/note"}})
					f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
					ids = append(ids, b.ID)
					return b
				}
				post := func(owner board.Board, kind string, count int) {
					for n := range count {
						input := args{"kind": kind, "subject": fmt.Sprintf("%s %d", kind, n+1)}
						if kind == "action" {
							// Some actions wait on a trigger, so they cannot be acted on yet.
							input["fields"] = args{"blocking": false}
							if n < 2 {
								input["fields"] = args{"blocking": false, "trigger": "Pilot deployed", "trigger_pending": true}
							}
						}
						f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner.ID), f.admin, "", 201, input)
					}
				}
				// Sorted first, so that opening on a later board shows these were passed over.
				blocked := create("Waiting work")
				for n := range 2 {
					f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", blocked.ID), f.admin, "", 201,
						args{"kind": "action", "subject": fmt.Sprintf("waiting %d", n+1), "fields": args{"blocking": false, "trigger": "Pilot deployed"}})
				}
				parked := create("Parked work")
				post(parked, "todo", 2)
				post(parked, "host/task", 3)
				reported := create("Reported board")
				post(reported, "decision", 7)
				post(reported, "fyi", 6)
				post(reported, "action", 15)
				post(reported, "todo", 3)
				post(reported, "host/task", 49)
				custom := create("Custom kinds")
				post(custom, "local/check", 1)
				post(custom, "local/note", 1)
				launch := func(boards []int64) string {
					body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": boards})
					fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
					return f.origin + "/decide#" + fragment.Encode()
				}
				runBrowser(t, f, "items-left.cjs", args{
					"launch": launch(ids), "browser": browser, "width": width, "admin": f.admin,
					"parked": parked.ID, "blocked": blocked.ID, "reported": reported.ID, "custom": custom.ID,
				})
			})
		}
	}
}
