package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/argus-foundry/takk/internal/release"
)

func TestReleaseNoticeNeedsACredential(t *testing.T) {
	f := setup(t)
	// Not mounted unless the standalone server asks, so embedding hosts have none.
	unmounted := httptest.NewRecorder()
	f.mux.ServeHTTP(unmounted, httptest.NewRequest("GET", "http://127.0.0.1:7337/api/v1/release", nil))
	if unmounted.Code != http.StatusNotFound {
		t.Fatalf("unmounted = %d", unmounted.Code)
	}
	notice := release.Notice{Current: "v1.4.0", Latest: "v1.5.0", Command: "~/bin/cli update"}
	MountRelease(f.mux, f.service, func() release.Notice { return notice })
	f.call(t, "GET", "/api/v1/release", 401, nil, nil)
	f.call(t, "GET", "/api/v1/release", 401, nil, bearer("nonsense"))
	for _, secret := range []string{f.agent, f.human} {
		if got := decode[release.Notice](t, f.call(t, "GET", "/api/v1/release", 200, nil, bearer(secret)).Body); got != notice {
			t.Fatalf("notice = %+v", got)
		}
	}
	f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": "One"}, bearer(f.admin))
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, bearer(f.admin))
	ticket := decode[struct{ Ticket string }](t, f.call(t, "POST", "/api/v1/human-tickets", 201, map[string]any{"board_ids": []int64{1}}, bearer(f.human)).Body)
	exchange := f.call(t, "POST", "/api/v1/human-sessions", 201, ticket, map[string]string{"Origin": "http://127.0.0.1:7337"})
	cookie := exchange.Result().Cookies()[0]
	f.call(t, "GET", "/api/v1/release", 200, nil, map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
}
