package release

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
)

type fakeRelease struct {
	tag, body, sum string
	requests       []*http.Request
}

func (f *fakeRelease) serve(t *testing.T) Source {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r.Clone(t.Context()))
		switch {
		case r.URL.Path == "/latest" && f.tag != "":
			fmt.Fprintf(w, `{"tag_name":%q,"name":"ignored"}`, f.tag)
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			sum := f.sum
			if sum == "" {
				sum = fmt.Sprintf("%x", sha256.Sum256([]byte(f.body)))
			}
			fmt.Fprintf(w, "%s  %s-linux-arm64-extra\n%s *%s-linux-amd64\n", strings.Repeat("1", 64), brand.Name, sum, brand.Name)
		case strings.HasSuffix(r.URL.Path, "-linux-amd64"):
			fmt.Fprint(w, f.body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return Source{Latest: server.URL + "/latest", Downloads: server.URL + "/download", Client: server.Client()}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"v1.5.0", "v1.4.0", true},
		{"v1.10.0", "v1.9.9", true},
		{"v1.4.0", "v1.4.0", false},
		{"v1.4.0", "v1.5.0", false},
		// A checkout past a tag is ahead of it and behind the next one.
		{"v1.4.0", "v1.4.1-0.20261206000000-abcdefabcdef+dirty", false},
		{"v1.4.1", "v1.4.1-0.20261206000000-abcdefabcdef", true},
		{"v1.5.0", "dev", false},
		{"1.5.0", "v1.4.0", false},
	} {
		if got := Newer(tc.a, tc.b); got != tc.want {
			t.Errorf("Newer(%q, %q) = %t", tc.a, tc.b, got)
		}
	}
}

func TestLatestVersionRejectsOddTags(t *testing.T) {
	for _, tag := range []string{"", "1.2.0", "v1.2", "v1.2.0-rc1", "v1.2.0/../x", "<b>"} {
		f := &fakeRelease{tag: tag}
		if got, err := f.serve(t).LatestVersion(t.Context()); err == nil {
			t.Errorf("tag %q accepted as %q", tag, got)
		}
	}
}

func TestDownloadVerifiesChecksum(t *testing.T) {
	dir := t.TempDir()
	f := &fakeRelease{body: "binary"}
	dest := filepath.Join(dir, "staged")
	if err := f.serve(t).Download(t.Context(), "v1.5.0", "linux", "amd64", dest); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatalf("staged file: %v %v", info, err)
	}
	if got := f.requests[0].URL.Path; got != "/download/v1.5.0/checksums.txt" {
		t.Fatalf("requested %s", got)
	}
	bad := &fakeRelease{body: "tampered", sum: strings.Repeat("0", 64)}
	dest = filepath.Join(dir, "bad")
	if err := bad.serve(t).Download(t.Context(), "v1.5.0", "linux", "amd64", dest); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("mismatch: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("a bad download was left behind")
	}
	if err := bad.serve(t).Download(t.Context(), "v1.5.0", "plan9", "amd64", dest); err == nil || !strings.Contains(err.Error(), "no published binary") {
		t.Fatalf("unsupported platform: %v", err)
	}
}

func TestCheckAsksOnceADayAndSendsNothingExtra(t *testing.T) {
	dir := t.TempDir()
	f := &fakeRelease{tag: "v1.5.0"}
	source := f.serve(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	Check(t.Context(), dir, source, now)
	Check(t.Context(), dir, source, now.Add(23*time.Hour))
	if len(f.requests) != 1 || Cached(dir) != "v1.5.0" {
		t.Fatalf("requests = %d, cached %q", len(f.requests), Cached(dir))
	}
	r := f.requests[0]
	if r.Method != http.MethodGet || r.URL.RawQuery != "" || r.UserAgent() != brand.Name || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		t.Fatalf("request carried extra data: %s %s %v", r.Method, r.URL, r.Header)
	}
	f.tag = "v1.6.0"
	Check(t.Context(), dir, source, now.Add(25*time.Hour))
	if len(f.requests) != 2 || Cached(dir) != "v1.6.0" {
		t.Fatalf("next day: requests = %d, cached %q", len(f.requests), Cached(dir))
	}
}

func TestCheckOfflineKeepsTheIntervalAndTheLastAnswer(t *testing.T) {
	dir := t.TempDir()
	f := &fakeRelease{tag: "v1.5.0"}
	source := f.serve(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	Check(t.Context(), dir, source, now)
	f.tag = "" // the lookup now fails
	Check(t.Context(), dir, source, now.Add(25*time.Hour))
	Check(t.Context(), dir, source, now.Add(26*time.Hour))
	if len(f.requests) != 2 || Cached(dir) != "v1.5.0" {
		t.Fatalf("requests = %d, cached %q", len(f.requests), Cached(dir))
	}
}

func TestNotice(t *testing.T) {
	dir := t.TempDir()
	if got := NoticeFor(dir, "v1.4.0", "cmd", true); got != (Notice{Current: "v1.4.0"}) {
		t.Fatalf("nothing known: %+v", got)
	}
	Check(t.Context(), dir, (&fakeRelease{tag: "v1.5.0"}).serve(t), time.Now())
	if got := NoticeFor(dir, "v1.4.0", "cmd", true); got != (Notice{Current: "v1.4.0", Latest: "v1.5.0", Command: "cmd"}) {
		t.Fatalf("newer: %+v", got)
	}
	for _, current := range []string{"v1.5.0", "v1.6.0", "dev"} {
		if got := NoticeFor(dir, current, "cmd", true); got.Latest != "" || got.Command != "" {
			t.Errorf("%s: %+v", current, got)
		}
	}
	if got := NoticeFor(dir, "v1.4.0", "cmd", false); got.Latest != "" {
		t.Fatalf("check off: %+v", got)
	}
	if err := RecordFailure(dir, "v1.5.0", "the download\nfailed"); err != nil {
		t.Fatal(err)
	}
	if got := NoticeFor(dir, "v1.4.0", "cmd", false); got.Latest != "v1.5.0" || got.Error != "the download failed" || got.Command != "cmd" {
		t.Fatalf("failed update with the check off: %+v", got)
	}
	if got := NoticeFor(dir, "v1.5.0", "cmd", true); got.Error != "" {
		t.Fatalf("stale failure: %+v", got)
	}
	ClearFailure(dir)
	if got := NoticeFor(dir, "v1.4.0", "cmd", true); got.Error != "" {
		t.Fatalf("cleared: %+v", got)
	}
}
