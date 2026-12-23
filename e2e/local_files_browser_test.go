//go:build e2e

package e2e

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/config"
)

func TestLocalFilesInChromium(t *testing.T) {
	requireChromium(t)
	f, stop := setup(t)
	input := decision("Review local files")
	input["body"] = "Open \"/tmp/photo test.png\", ~/readme.md, /tmp/code.txt, /tmp/large.txt, /tmp/private.txt, /tmp/page.html, /tmp/a-very-long-report-name-that-has-to-be-truncated-in-the-bar.pdf."
	f.rest(t, f.client, "POST", f.boardPath+"/items", f.admin, "", 201, input)
	stop()
	cfg, err := config.LoadSaved(f.data, filepath.Join(f.data, "config.toml"))
	check(t, err)
	host, err := embed.New(t.Context(), embed.Options{
		DataDir: f.data, Settings: cfg.Settings(), LocalFilesBaseURL: "/api/local-files",
	})
	check(t, err)
	t.Cleanup(func() { _ = host.Close() })
	srv := httptest.NewServer(host)
	t.Cleanup(srv.Close)
	f.origin = srv.URL
	launch := func() string {
		ticket := decode[struct{ Ticket string }](t, f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201,
			args{"board_ids": []int64{f.boardID}}))
		fragment := url.Values{"ticket": {ticket.Ticket}, "board": {fmt.Sprint(f.boardID)}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "local-files.cjs", args{
		"desktop": launch(), "mobile": launch(),
	})
}
