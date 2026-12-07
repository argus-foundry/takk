//go:build e2e

package e2e

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
)

// TestUpdateNoticeInChromium runs a released build that already knows about a
// newer release, and checks the notice in Decide. The cached check is fresh, so
// the server asks GitHub nothing.
func TestUpdateNoticeInChromium(t *testing.T) {
	requireChromium(t)
	f, stop := setup(t)
	stop()
	// Lay the files out as an installation does, so the notice names the
	// short command a user would see.
	home := filepath.Dir(f.data)
	installed := filepath.Join(home, "."+brand.Name)
	check(t, os.MkdirAll(filepath.Join(installed, "bin"), 0700))
	check(t, os.Rename(f.data, filepath.Join(installed, "data")))
	f.data, f.binary = filepath.Join(installed, "data"), filepath.Join(installed, "bin", brand.Name)
	f.env = append(f.env, brand.EnvPrefix()+"DATA_DIR="+f.data)
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", "-X github.com/argus-foundry/takk/embed.Version=v1.4.0", "-o", f.binary, "../cmd/takk")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	cached := fmt.Sprintf(`{"checked_at":%q,"latest":"v1.5.0"}`, time.Now().UTC().Format(time.RFC3339))
	check(t, os.WriteFile(filepath.Join(f.data, "update-check.json"), []byte(cached), 0600))
	f.start(t)
	f.rest(t, f.client, "POST", f.boardPath+"/items", f.admin, "", 201, args{"kind": "fyi", "subject": "The nightly import finished", "body": "No rows were skipped."})
	launch := func() string {
		body := f.rest(t, f.client, "POST", "/api/v1/human-tickets", f.human, "", 201, args{"board_ids": []int64{f.boardID}})
		fragment := url.Values{"ticket": {decode[struct{ Ticket string }](t, body).Ticket}}
		return f.origin + "/decide#" + fragment.Encode()
	}
	runBrowser(t, f, "release.cjs", args{"desktopLaunch": launch(), "phoneLaunch": launch()})
}
