//go:build e2e

package e2e

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/config"
)

const tableBody = `The pilot is not affected. A read-only check found nobody affected.
| What the user sees | Today | Option 1 (dashboard) | Option 2 (each report) |
|---|---|---|---|
| A headline number | 0 | "This section is not available." | "–", "Hidden for your role" |
| A **filter** list that reads ` + "`hidden|data`" + ` | [empty list](https://example.test/list) | "couldn't load. Retry" | ~~empty~~ list |
Picture with made-up data: /private/tmp/claude-501/s/895028070727/scratchpad/hidden/sample/host-error-sample.png

## Also in this body
> A quoted line
- [x] Checked the pilot
- [ ] Tell the merchants
---
3. Third step
` + "```\nSELECT * FROM a_table_with_a_very_long_name WHERE another_very_long_column_name = 'x | y';\n```"

func TestMarkdownAndImageZoomInBrowsers(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		t.Run(browser, func(t *testing.T) {
			f, stop := setup(t)
			input := decision("Which layout should the error use?")
			input["body"] = tableBody
			f.rest(t, f.client, "POST", f.boardPath+"/items", f.admin, "", 201, input)
			input = decision("Preview the files")
			input["body"] = "Open /tmp/report.md, /tmp/tall.png, /tmp/wide.png, /tmp/small.png, /tmp/strip.png and /tmp/square.png."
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
			runBrowser(t, f, "markdown-zoom.cjs", args{
				"browser": browser, "desktop": launch(), "mobile": launch(),
				"markdown": "# Report\n" + strings.ReplaceAll(tableBody, "## Also", "### Also"),
			})
		})
	}
}
