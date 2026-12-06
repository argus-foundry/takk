//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// footerSizeCount is the number of viewport sizes in decide-footer.cjs.
const footerSizeCount = 11

// TestDecideActionBarAnchorsInChromium opens a board of long decisions at phone, tablet and
// dual-screen sizes in both orientations and checks that the action bar sits at the bottom of the
// viewport and never covers the last card.
func TestDecideActionBarAnchorsInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	long := strings.Repeat("This draft has been open for a while and the reviewer needs the whole context to answer. ", 12)
	for i := range 3 {
		input := decision(fmt.Sprintf("Long decision %d", i+1))
		input["body"] = long
		decode[board.Item](t, f.rest(t, f.client, "POST", f.boardPath+"/items", f.admin, "", 201, input))
	}
	launches := make([]string, footerSizeCount)
	for i := range launches {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": []int64{f.boardID}})
		fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
		launches[i] = f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "decide-footer.cjs", args{"launches": launches})
}
