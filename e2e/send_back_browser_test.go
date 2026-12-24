//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestDecideSendBack(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, _ := setup(t)
				agent := f.httpMCP(t)
				post := func(subject string, blocking bool) board.Item {
					return call[board.Item](t, agent, "board_post", args{"kind": "action", "subject": subject,
						"body": "Approve the vendor quote in the finance portal.", "fields": args{"blocking": blocking}})
				}
				quote := post("Approve the vendor quote", true)
				annotated := post("Rotate the signing key", false)
				pictured := post("Plug in the test device", false)
				runBrowser(t, f, "send-back.cjs", args{
					"launch": f.reviewURL(t).String(), "browser": browser, "width": width, "admin": f.admin,
					"quote": quote, "annotated": annotated, "pictured": pictured,
				})
				inbox := call[answers](t, agent, "board_answers", args{"board_id": f.boardID})
				var summaries strings.Builder
				for _, notice := range inbox.Notices {
					summaries.WriteString(notice.Summary)
				}
				for _, part := range []string{"SENT BACK, NOT done", "The quote expired.", "still sent back", "Annotations: 1", "Attached images: 1", "(done)"} {
					if !strings.Contains(summaries.String(), part) {
						t.Fatalf("notices lack %q:\n%s", part, summaries.String())
					}
				}
			})
		}
	}
}
