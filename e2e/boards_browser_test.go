//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideBoardRailInChromium covers folding empty boards, archiving and
// restoring boards, and the rail dot for closed items and reused item IDs.
func TestDecideBoardRailInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	create := func(name string, parent int64, order int) board.Board {
		b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": name}))
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"parent_board_id": parent, "sort_order": order})
		f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
		return b
	}
	post := func(owner int64, input args) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner), f.admin, "", 201, input))
	}
	f.rest(t, f.client, "PATCH", f.boardPath, f.admin, "", 200, args{"sort_order": 0})
	main := post(f.boardID, decision("Pick a launch date"))
	quiet := create("Quiet board", 0, 10)
	closing := create("Closing board", 0, 20)
	notes := post(closing.ID, args{"kind": "fyi", "subject": "Release notes are out"})
	parked := create("Parked board", 0, 30)
	deferred := post(parked.ID, args{"kind": "fyi", "subject": "Parked update"})
	f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/items/%d/attention", deferred.ID), f.admin, "", 200,
		args{"deferred": true, "expected_revision": deferred.Revision})
	parent := create("Team", 0, 40)
	child := create("Team child", parent.ID, 0)
	post(child.ID, args{"kind": "todo", "subject": "Child work"})
	hosted := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, args{"name": "Hosted", "external_key": "host:1"}))
	hostedPath := fmt.Sprintf("/api/v1/boards/%d", hosted.ID)
	f.rest(t, f.client, "PATCH", hostedPath, f.admin, "", 200, args{"sort_order": 50})
	f.rest(t, f.client, "PUT", hostedPath+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
	post(hosted.ID, args{"kind": "fyi", "subject": "Host update"})

	launch := func(boardID int64) string {
		token := decode[struct{ Ticket string }](t, f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201,
			args{"board_ids": []int64{f.boardID, quiet.ID, closing.ID, parked.ID, parent.ID, child.ID, hosted.ID}}))
		fragment := url.Values{"ticket": {token.Ticket}}
		if boardID != 0 {
			fragment.Set("board", fmt.Sprint(boardID))
		}
		return f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "decide-boards.cjs", args{
		"desktopLaunch": launch(0), "selectedLaunch": launch(quiet.ID), "archivedLaunch": launch(parked.ID), "phoneLaunch": launch(0), "themeLaunch": launch(0),
		"origin": f.origin, "agent": f.agent, "admin": f.admin, "human": f.human, "mainBoard": f.boardID, "main": main,
		"quiet": quiet, "closing": closing, "notes": notes, "parked": parked, "parent": parent, "child": child, "hosted": hosted,
	})
	events := decode[board.Board](t, f.rest(t, f.client, "GET", fmt.Sprintf("/api/v1/boards/%d", quiet.ID), f.admin, "", 200, nil))
	if events.Archived {
		t.Fatal("an agent post did not bring the quiet board back")
	}
}
