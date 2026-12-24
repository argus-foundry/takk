//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideSubmitKeepsPlace covers where Submit leaves the reader: the active
// card holds its place on screen and the result floats in a toast.
func TestDecideSubmitKeepsPlace(t *testing.T) {
	requireChromium(t)
	// How many decisions each scenario's own board starts with.
	scenarios := map[string]int{
		"above": 8, "below": 8, "submitted": 8, "previous": 6, "last": 8, "empty": 2,
		"live": 8, "typing": 8, "review": 8, "inflight": 6, "requeued": 4, "hover": 4, "blockers": 4, "archived": 6, "tall": 4, "failure": 8, "refresh": 6, "toast": 8, "framed": 6,
	}
	for _, browser := range []string{"chromium", "webkit"} {
		for _, width := range []string{"desktop", "phone"} {
			t.Run(browser+"/"+width, func(t *testing.T) {
				f, _ := setup(t)
				launches, items, boards := map[string]string{}, map[string][]board.Item{}, map[string]int64{}
				for name, count := range scenarios {
					b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": "Place " + name}))
					path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
					f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
					for n := range count {
						input := decision(fmt.Sprintf("Question %d", n+1))
						input["body"] = "Choose a rollout plan." + strings.Repeat("\n\nThe pilot ran for two weeks and support volume stayed level.", 2)
						items[name] = append(items[name], decode[board.Item](t, f.rest(t, f.client, "POST", path+"/items", f.admin, "", 201, input)))
					}
					body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": []int64{b.ID}})
					fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
					launches[name], boards[name] = f.origin+"/decide#"+fragment.Encode(), b.ID
				}
				runBrowser(t, f, "submit-place.cjs", args{
					"browser": browser, "width": width, "origin": f.origin, "admin": f.admin,
					"launches": launches, "items": items, "boards": boards, "extra": decision("Arrived during submit"),
					"only": os.Getenv("SUBMIT_PLACE_ONLY"),
				})
			})
		}
	}
}
