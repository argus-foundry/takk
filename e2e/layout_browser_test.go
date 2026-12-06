//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// narrowLaunchCount is the number of widths in NARROW_WIDTHS in decide-layout.cjs.
const narrowLaunchCount = 8

// TestDecideLayoutPolishInChromium covers the rail's empty-boards switch, the
// toolbar's board menu, Show deferred only when something is deferred, and the
// narrow header menu (it folds at 720px and below, so
// the header fits the 481-600px desktop pane and the width where Back to Argus no longer fits).
func TestDecideLayoutPolishInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	create := func(name string, order int, externalKey string) board.Board {
		input := args{"name": name}
		if externalKey != "" {
			input["external_key"] = externalKey
		}
		b := decode[board.Board](t, f.rest(t, f.client, "POST", "/api/v1/boards", f.admin, "", 201, input))
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.rest(t, f.client, "PATCH", path, f.admin, "", 200, args{"sort_order": order})
		f.rest(t, f.client, "PUT", path+"/members/reviewer", f.admin, "", 204, args{"allowed": true})
		return b
	}
	post := func(owner int64, input args) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "POST", fmt.Sprintf("/api/v1/boards/%d/items", owner), f.admin, "", 201, input))
	}
	f.rest(t, f.client, "PATCH", f.boardPath, f.admin, "", 200, args{"sort_order": 0})
	plain := post(f.boardID, args{"kind": "fyi", "subject": "Plain update"})
	quiet := create("Quiet board", 10, "")
	parked := create("Parked board", 20, "")
	deferred := post(parked.ID, args{"kind": "fyi", "subject": "Parked update"})
	f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/items/%d/attention", deferred.ID), f.admin, "", 200,
		args{"deferred": true, "expected_revision": deferred.Revision})
	post(parked.ID, args{"kind": "fyi", "subject": "Open update"})
	history := create("History board", 30, "")
	post(history.ID, args{"kind": "fyi", "subject": "Still open"})
	finished := post(history.ID, args{"kind": "fyi", "subject": "Finished update"})
	hosted := create("Hosted", 40, "host:1")
	post(hosted.ID, args{"kind": "fyi", "subject": "Host update"})

	// The narrow-header checks open this board: two decisions give the header its "Question 1 of 2" pager.
	pane := create("Pane board", 50, "")
	post(pane.ID, args{"kind": "decision", "subject": "First pane question"})
	post(pane.ID, args{"kind": "decision", "subject": "Second pane question"})
	// Each width dismisses and submits one update, so every width needs its own.
	for i := range narrowLaunchCount {
		post(pane.ID, args{"kind": "fyi", "subject": fmt.Sprintf("Pane update %d", i+1)})
	}

	launch := func() string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{
			"board_ids":   []int64{f.boardID, quiet.ID, parked.ID, history.ID, hosted.ID, pane.ID},
			"return_link": args{"url": "/app", "label": "Back to Argus"},
		})
		fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	paneLaunch := func() string {
		return strings.Replace(launch(), "/decide#", fmt.Sprintf("/decide?board=%d#", pane.ID), 1)
	}
	narrowLaunches := make([]string, narrowLaunchCount)
	for i := range narrowLaunches {
		narrowLaunches[i] = paneLaunch()
	}
	runBrowser(t, f, "decide-layout.cjs", args{
		"desktopLaunch": launch(), "phoneLaunch": launch(), "wideLaunch": launch(), "narrowLaunches": narrowLaunches, "origin": f.origin, "human": f.human,
		"mainBoard": f.boardID, "plain": plain, "quiet": quiet, "parked": parked, "history": history, "finished": finished, "hosted": hosted,
	})
}
