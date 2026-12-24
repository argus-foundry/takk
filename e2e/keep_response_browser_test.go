//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestDecideKeepsChosenResponse(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, _ := setup(t)
				agent := f.httpMCP(t)
				post := func(kind, subject string) board.Item {
					input := args{"kind": kind, "subject": subject, "body": "Approve the vendor quote in the finance portal."}
					if kind == "action" {
						input["fields"] = args{"blocking": false}
					}
					return call[board.Item](t, agent, "board_post", input)
				}
				items := args{}
				// Posting order is card order: the plain comment card comes last.
				for _, name := range []string{"reopen", "key", "double", "repeat", "after", "sendBack", "comment", "conflict"} {
					items[name] = post("action", "Action "+name)
				}
				items["fyiDismiss"] = post("fyi", "Status dismiss")
				items["fyiBoth"] = post("fyi", "Status comment and dismiss")
				items["todoStart"] = post("todo", "Todo start")
				items["todoDropped"] = post("todo", "Todo dropped")
				items["launch"] = f.reviewURL(t).String()
				items["browser"] = browser
				items["width"] = width
				items["admin"] = f.admin
				runBrowser(t, f, "keep-response.cjs", items)

				inbox := call[answers](t, agent, "board_answers", args{"board_id": f.boardID})
				var summaries strings.Builder
				for _, notice := range inbox.Notices {
					summaries.WriteString(notice.Summary)
				}
				for _, part := range []string{"context for reopen", "context for key", "context added after", "(done)", "Attached images: 1"} {
					if !strings.Contains(summaries.String(), part) {
						t.Fatalf("notices lack %q:\n%s", part, summaries.String())
					}
				}
			})
		}
	}
}
