//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestDecideTodoSendBack(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, _ := setup(t)
				agent := f.httpMCP(t)
				post := func(subject string) board.Item {
					return call[board.Item](t, agent, "board_post", args{"kind": "todo", "subject": subject,
						"body": "Remove the old feature flags from the service."})
				}
				later := post("Remove the old flags")
				annotated := post("Archive the old reports")
				begun := post("Update the runbook")
				runBrowser(t, f, "todo-send-back.cjs", args{
					"launch": f.reviewURL(t).String(), "browser": browser, "width": width,
					"later": later, "annotated": annotated, "begun": begun,
				})
				inbox := call[answers](t, agent, "board_answers", args{"board_id": f.boardID})
				var summaries strings.Builder
				for _, notice := range inbox.Notices {
					summaries.WriteString(notice.Summary)
				}
				for _, part := range []string{"SENT BACK, NOT done", "The todo was not started", "The flags are still in use.", "Annotations: 1", "(start)", "(done)"} {
					if !strings.Contains(summaries.String(), part) {
						t.Fatalf("notices lack %q:\n%s", part, summaries.String())
					}
				}
			})
		}
	}
}
