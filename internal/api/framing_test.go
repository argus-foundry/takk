package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

func TestOnlyDecideAllowsSameOriginFraming(t *testing.T) {
	f := setup(t)
	MountSettings(f.mux, f.service, "owner", &testSettings{}, config.ThemePreference{Store: theme.Store{DataDir: t.TempDir()}})
	for path, ancestors := range map[string]string{
		"/decide":               "'self'",
		"/decide?board=1":       "'self'",
		"/decide/app.js":        "'none'",
		"/settings":             "'none'",
		"/settings/settings.js": "'none'",
	} {
		header := f.call(t, "GET", path, http.StatusOK, nil, nil).Header()
		images := ""
		if ancestors == "'self'" {
			images = "img-src 'self' blob:; "
		}
		want := "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " + images + "base-uri 'none'; frame-ancestors " + ancestors + "; form-action 'none'"
		if got := strings.Join(header.Values("Content-Security-Policy"), " | "); got != want {
			t.Errorf("%s CSP = %q, want %q", path, got, want)
		}
		if got := header.Get("X-Frame-Options"); got != "" {
			t.Errorf("%s X-Frame-Options = %q, want none", path, got)
		}
	}
}
