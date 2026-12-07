//go:build e2e

package e2e

import (
	"net/url"
	"testing"
)

// TestDecideFramedInChromium covers Decide inside a same-origin frame, as a
// host that proxies it on its own origin shows it.
func TestDecideFramedInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	launch := func() string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{
			"board_ids":   []int64{f.boardID},
			"return_link": args{"url": "/host?returned", "label": "Return to host"},
		})
		fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "decide-frame.cjs", args{
		"origin": f.origin, "framed": launch(), "standalone": launch(),
		"boardPath": f.boardPath, "admin": f.admin, "decision": decision("Framed decision"),
	})
}
