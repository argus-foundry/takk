//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideRailFooterInChromium covers the rail footer holding the empty-boards
// switch: it stays at the bottom edge of the rail and the phone drawer, and a
// long board list scrolls above it, never beneath it.
func TestDecideRailFooterInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	create := func(name string, order int) board.Board {
		b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": name}))
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"sort_order": order})
		f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
		return b
	}
	post := func(owner int64) {
		f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner), f.admin, "", 201, args{"kind": "fyi", "subject": "Update"})
	}
	f.rest(t, f.client, "PATCH", f.boardPath, f.admin, "", 200, args{"sort_order": 0})
	post(f.boardID)
	quiet := create("Quiet board", 1)
	few := []int64{f.boardID, quiet.ID}
	many := append([]int64{}, few...)
	for i := range 40 {
		b := create(fmt.Sprintf("Busy board %02d", i+1), 10+i)
		post(b.ID)
		many = append(many, b.ID)
	}
	var archived []int64
	for i := range 20 {
		b := create(fmt.Sprintf("Old board %02d", i+1), 100+i)
		f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/archive", b.ID), f.human, "", 200, nil)
		archived = append(archived, b.ID)
	}
	launch := func(ids []int64) string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": ids})
		fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	everything := append(append([]int64{}, many...), archived...)
	runBrowser(t, f, "decide-rail.cjs", args{
		"fewDesktop": launch(few), "fewPhone": launch(few),
		"manyDesktop": launch(many), "manyPhone": launch(many),
		"archivedDesktop": launch(everything), "archivedPhone": launch(everything),
	})
}
