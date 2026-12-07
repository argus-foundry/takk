package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/release"
)

// updateRig is a private home, data directory and port for applying updates.
type updateRig struct {
	t         *testing.T
	bin, data string
	target    string
}

func newUpdateRig(t *testing.T) updateRig {
	t.Helper()
	root := t.TempDir()
	r := updateRig{t: t, bin: filepath.Join(root, "bin"), data: filepath.Join(root, "data")}
	r.target = filepath.Join(r.bin, brand.Name)
	for _, dir := range []string{r.bin, r.data} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	// Resolve Go's caches before HOME moves.
	for _, name := range []string{"GOPATH", "GOCACHE", "GOMODCACHE"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(out)))
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv(brand.EnvPrefix()+"PORT", strconv.Itoa(port))
	t.Setenv(brand.EnvPrefix()+"CONFIG", "")
	t.Setenv(brand.EnvPrefix()+"DATA_DIR", "")
	// The servers built here must not ask GitHub for releases.
	if err := os.WriteFile(filepath.Join(r.data, "config.toml"), []byte("update_check = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stopDetached(context.Background(), r.data) })
	return r
}

// build compiles the CLI as the given release.
func (r updateRig) build(name, version string) string {
	r.t.Helper()
	path := filepath.Join(r.bin, name)
	cmd := exec.Command("go", "build", "-ldflags", "-X github.com/argus-foundry/takk/embed.Version="+version, "-o", path, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("build %s: %v\n%s", version, err, out)
	}
	return path
}

// script writes a stand-in CLI that reports version; serve exits at once.
func (r updateRig) script(name, version string) string {
	r.t.Helper()
	path := filepath.Join(r.bin, name)
	body := "#!/bin/sh\n[ \"$1\" = --version ] || exit 1\necho '" + brand.Name + " " + version + "'\n"
	if err := os.WriteFile(path, []byte(body), 0755); err != nil {
		r.t.Fatal(err)
	}
	return path
}

func (r updateRig) start() {
	r.t.Helper()
	if _, err := startServer(r.t.Context(), r.data, r.target, pendingSwap{}); err != nil {
		r.t.Fatal(err)
	}
}

func (r updateRig) serving() string {
	r.t.Helper()
	record, active, err := managedServer(r.t.Context(), r.data)
	if err != nil {
		r.t.Fatal(err)
	}
	if !active {
		return ""
	}
	version, err := record.version(r.t.Context())
	if err != nil {
		r.t.Fatal(err)
	}
	return version
}

func (r updateRig) installed() string {
	r.t.Helper()
	version, err := binaryVersion(r.t.Context(), r.target)
	if err != nil {
		r.t.Fatal(err)
	}
	return version
}

func (r updateRig) clean() {
	r.t.Helper()
	entries, err := os.ReadDir(r.bin)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || strings.HasSuffix(entry.Name(), previousSuffix) {
			r.t.Errorf("left over: %s", entry.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(r.data, release.PendingFile)); !os.IsNotExist(err) {
		r.t.Error("the pending marker was left behind")
	}
}

func TestApplyUpdateKeepsAStoppedServerStopped(t *testing.T) {
	r := newUpdateRig(t)
	r.script(brand.Name, "v1.0.0")
	if err := release.RecordFailure(r.data, "v1.1.0", "offline"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := applyUpdate(t.Context(), r.script(".staged", "v1.1.0"), r.target, r.data, &out); err != nil {
		t.Fatal(err)
	}
	if r.installed() != "v1.1.0" || r.serving() != "" || !strings.Contains(out.String(), "Installed") {
		t.Fatalf("installed %s, serving %q, output %q", r.installed(), r.serving(), out.String())
	}
	if version, _ := release.Failure(r.data); version != "" {
		t.Fatal("a successful update kept the old error")
	}
	r.clean()
}

func TestApplyUpdateNeverDowngrades(t *testing.T) {
	r := newUpdateRig(t)
	r.script(brand.Name, "v1.2.0")
	if err := applyUpdate(t.Context(), r.script(".staged", "v1.1.0"), r.target, r.data, io.Discard); err != nil {
		t.Fatal(err)
	}
	if r.installed() != "v1.2.0" {
		t.Fatalf("installed %s", r.installed())
	}
	r.clean()
}

func TestApplyUpdateRestartsOrRestoresTheServer(t *testing.T) {
	r := newUpdateRig(t)
	r.build(brand.Name, "v1.0.0")
	r.start()

	// A release whose server does not start is rolled back.
	err := applyUpdate(t.Context(), r.script(".broken", "v1.0.2"), r.target, r.data, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "v1.0.2") {
		t.Fatalf("broken release: %v", err)
	}
	if r.installed() != "v1.0.0" || r.serving() != "v1.0.0" {
		t.Fatalf("after rollback: installed %s, serving %q", r.installed(), r.serving())
	}
	if version, reason := release.Failure(r.data); version != "v1.0.2" || reason == "" {
		t.Fatalf("recorded failure: %q %q", version, reason)
	}
	r.clean()

	var out bytes.Buffer
	if err := applyUpdate(t.Context(), r.build(".staged", "v1.0.3"), r.target, r.data, &out); err != nil {
		t.Fatal(err)
	}
	if r.installed() != "v1.0.3" || r.serving() != "v1.0.3" || !strings.Contains(out.String(), "Restarted") {
		t.Fatalf("installed %s, serving %q, output %q", r.installed(), r.serving(), out.String())
	}
	r.clean()

	// A swap killed between stopping and starting is finished by the next run.
	if err := stopDetached(t.Context(), r.data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.data, release.PendingFile), []byte(`{"running":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdate(t.Context(), r.target, r.target, r.data, io.Discard); err != nil {
		t.Fatal(err)
	}
	if r.serving() != "v1.0.3" {
		t.Fatalf("interrupted swap: serving %q", r.serving())
	}
	r.clean()
}

func TestUpdateCommand(t *testing.T) {
	tag := "v1.5.0"
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" && tag != "" {
			_, _ = w.Write([]byte(`{"tag_name":"` + tag + `"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer github.Close()
	r := newUpdateRig(t)
	plugin := "v1.4.0"
	applied := false
	u := updater{
		source:  release.Source{Latest: github.URL + "/latest", Downloads: github.URL + "/download", Client: github.Client()},
		current: "v1.4.0", binary: r.target,
		apply: func(context.Context, string, string, string, io.Writer, io.Writer) error {
			applied = true
			return nil
		},
		pluginVersion: func(context.Context) string { return plugin },
	}
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := u.run(t.Context(), append([]string{"--data-dir", r.data}, args...), &out, &out)
		return out.String(), err
	}
	r.script(brand.Name, "v1.4.0")
	pluginHint := "claude plugin update " + brand.Name + "@" + brand.Name

	out, err := run("--check")
	if err != nil || !strings.Contains(out, "v1.5.0 is available") || !strings.Contains(out, pluginHint) ||
		!strings.Contains(out, "run /reload-plugins in Claude Code") || strings.Contains(out, "restart Claude") || applied {
		t.Fatalf("check: %q (%v)", out, err)
	}
	// No asset is published: nothing changes and the message says how to build.
	out, err = run()
	if err == nil || !strings.Contains(err.Error(), "unchanged") || !strings.Contains(err.Error(), "go install") || applied {
		t.Fatalf("download failure: %q (%v)", out, err)
	}

	u.current, plugin = "v1.5.0", "v1.5.0"
	out, err = run()
	if err != nil || !strings.Contains(out, "up to date") || strings.Contains(out, "claude plugin") {
		t.Fatalf("current: %q (%v)", out, err)
	}
	plugin = "" // no Claude Code
	u.current = "v1.4.0"
	if out, err = run("--check"); err != nil || strings.Contains(out, "plugin") {
		t.Fatalf("without Claude Code: %q (%v)", out, err)
	}

	u.current = "dev"
	if out, err = run(); err != nil || !strings.Contains(out, "local build") {
		t.Fatalf("dev build: %q (%v)", out, err)
	}

	checkout := t.TempDir()
	for _, dir := range []string{"bin", filepath.Join("cmd", brand.Name)} {
		if err := os.MkdirAll(filepath.Join(checkout, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(checkout, "go.mod"), []byte("module x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	u.binary = filepath.Join(checkout, "bin", brand.Name)
	if out, err = run(); err != nil || !strings.Contains(out, "git pull && ./quickstart.sh && ./stop.sh && ./start.sh") || applied {
		t.Fatalf("checkout: %q (%v)", out, err)
	}

	tag = ""
	u.binary, u.current = r.target, "v1.4.0"
	if out, err = run(); err == nil || !strings.Contains(err.Error(), "could not check") || applied {
		t.Fatalf("offline: %q (%v)", out, err)
	}
}

// Real binaries and a real server: each outcome ends with what happened.
func TestUpdateSaysWhatHappened(t *testing.T) {
	r := newUpdateRig(t)
	old, err := os.ReadFile(r.build("old", "v1.0.0"))
	if err != nil {
		t.Fatal(err)
	}
	incoming, err := os.ReadFile(r.build("incoming", "v1.0.3"))
	if err != nil {
		t.Fatal(err)
	}
	asset := brand.Name + "-" + runtime.GOOS + "-" + runtime.GOARCH
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.0.3"}`))
		case "/download/v1.0.3/checksums.txt":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(incoming), asset)
		case "/download/v1.0.3/" + asset:
			_, _ = w.Write(incoming)
		default:
			http.NotFound(w, req)
		}
	}))
	defer github.Close()
	u, err := newUpdater()
	if err != nil {
		t.Fatal(err)
	}
	u.source = release.Source{Latest: github.URL + "/latest", Downloads: github.URL + "/download", Client: github.Client()}
	u.binary, u.pluginVersion = r.target, func(context.Context) string { return "" }
	install := func(body []byte) {
		t.Helper()
		_ = os.Remove(r.target)
		if err := os.WriteFile(r.target, body, 0755); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(current, serving, want string, args ...string) {
		t.Helper()
		u.current = current
		var out bytes.Buffer
		if err := u.run(t.Context(), append([]string{"--data-dir", r.data}, args...), &out, &out); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out.String())
		}
		want = strings.ReplaceAll(want, "CLI", brand.Name)
		if got := strings.ReplaceAll(out.String(), shellQuote(r.target), "PATH"); got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
		if got := r.serving(); got != serving {
			t.Fatalf("serving %q, want %q", got, serving)
		}
	}

	install(old)
	r.start()
	expect("v1.0.0", "v1.0.0", "CLI v1.0.3 is available. You have v1.0.0. Run PATH update to install it.\n", "--check")
	expect("v1.0.0", "v1.0.3", "Updating CLI from v1.0.0 to v1.0.3.\nUpdated CLI v1.0.0 → v1.0.3 and restarted the server.\n")
	expect("v1.0.3", "v1.0.3", "CLI v1.0.3 is up to date.\n")
	expect("v1.0.3", "v1.0.3", "CLI v1.0.3 is up to date.\n", "--check")

	// The binary was replaced while an older server kept running.
	if err := stopDetached(t.Context(), r.data); err != nil {
		t.Fatal(err)
	}
	install(old)
	r.start()
	install(incoming)
	expect("v1.0.3", "v1.0.3", "CLI v1.0.3 was already installed. Restarted the server on v1.0.3.\n")

	if err := stopDetached(t.Context(), r.data); err != nil {
		t.Fatal(err)
	}
	install(old)
	expect("v1.0.0", "", "Updating CLI from v1.0.0 to v1.0.3.\nUpdated CLI v1.0.0 → v1.0.3.\n")
}

func TestWatchReleasesFollowsTheSetting(t *testing.T) {
	var requests atomic.Int32
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"tag_name":"v9.0.0"}`))
	}))
	defer github.Close()
	source := release.Source{Latest: github.URL, Client: github.Client()}
	dir := t.TempDir()
	cfg := config.Defaults(dir)
	path := filepath.Join(dir, "config.toml")
	if !cfg.UpdateCheck {
		t.Fatal("the release check is not on by default")
	}
	watch := func() {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		watchReleases(ctx, cfg, path, source, 10*time.Millisecond)
	}
	if err := os.WriteFile(path, []byte("update_check = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	watch()
	if requests.Load() != 0 || checksReleases(path, cfg) {
		t.Fatalf("turned off, yet %d requests", requests.Load())
	}
	if err := os.WriteFile(path, []byte("update_check = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	watch()
	if requests.Load() != 1 || release.Cached(dir) != "v9.0.0" {
		t.Fatalf("requests = %d, cached %q", requests.Load(), release.Cached(dir))
	}
	off := cfg
	off.UpdateCheck = false
	if configDigest(off) != configDigest(cfg) {
		t.Fatal("the setting is read live and must not make a server look out of date")
	}
}

func TestUpdateNoticeCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	data := filepath.Join(home, "."+brand.Name, "data")
	managed := filepath.Join(home, "."+brand.Name, "bin", brand.Name)
	if got, want := updateNoticeCommand(managed, data), "~/."+brand.Name+"/bin/"+brand.Name+" update"; got != want {
		t.Errorf("managed = %q, want %q", got, want)
	}
	if got, want := updateNoticeCommand("/opt/my tools/cli", data), "'/opt/my tools/cli' update"; got != want {
		t.Errorf("spaces = %q, want %q", got, want)
	}
	if got, want := updateNoticeCommand("/usr/bin/cli", "/elsewhere"), "/usr/bin/cli update --data-dir '/elsewhere'"; got != want {
		t.Errorf("custom data = %q, want %q", got, want)
	}
}

// The whole path with real binaries and a real server: the plugin is newer than
// the installed CLI, an MCP launch fetches it, and the server comes back on it.
func TestPluginUpdateUpgradesARunningServer(t *testing.T) {
	r := newUpdateRig(t) // private HOME and port; it also stops its own data dir
	launcher := newLauncherRig(t, "Darwin", "arm64")
	want := "v" + launcher.version
	incoming, err := os.ReadFile(r.build("incoming", want))
	if err != nil {
		t.Fatal(err)
	}
	launcher.publish(brand.Name+"-darwin-arm64", string(incoming), "")
	data := filepath.Join(launcher.home, "."+brand.Name, "data")
	r.data, r.target = data, launcher.managed()
	for _, dir := range []string{filepath.Dir(r.target), data} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.ReadFile(r.build("old", "v0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	launcher.write(r.target, string(old))
	launcher.write(filepath.Join(data, "cli-path"), r.target+"\n")
	launcher.write(filepath.Join(data, "config.toml"), "update_check = false\n")
	t.Setenv("HOME", launcher.home)
	launcher.env = append(launcher.env, brand.EnvPrefix()+"PORT="+os.Getenv(brand.EnvPrefix()+"PORT"))
	t.Cleanup(func() { _ = stopDetached(context.Background(), data) })
	r.start()
	if r.serving() != "v0.0.1" {
		t.Fatalf("serving %q before the update", r.serving())
	}

	// The old CLI's MCP proxy needs a project token this rig does not make; the
	// upgrade starts before it runs.
	_, _ = launcher.run("mcp")
	waitFor(t, "the new server", func() bool {
		record, active, err := managedServer(t.Context(), data)
		if err != nil || !active {
			return false
		}
		version, err := record.version(t.Context())
		return err == nil && version == want
	})
	waitFor(t, "cleanup", func() bool {
		_, err := os.Stat(filepath.Join(data, release.PendingFile))
		return os.IsNotExist(err) && len(launcher.binDir()) == 1
	})
	if r.installed() != want {
		t.Fatalf("installed %s", r.installed())
	}
	if version, reason := release.Failure(data); version != "" {
		t.Fatalf("recorded a failure: %s %s", version, reason)
	}
}

func TestRollbackOutlivesTheTimeAllowed(t *testing.T) {
	r := newUpdateRig(t)
	r.build(brand.Name, "v1.0.0")
	r.start()
	defer func(was time.Duration) { swapTimeout = was }(swapTimeout)
	swapTimeout = 3 * time.Second
	// The new server stays up without ever answering, until the time is spent.
	hung := filepath.Join(r.bin, ".hung")
	body := "#!/bin/sh\n[ \"$1\" = --version ] && { echo '" + brand.Name + " v1.0.1'; exit 0; }\nexec sleep 30\n"
	if err := os.WriteFile(hung, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdate(t.Context(), hung, r.target, r.data, io.Discard); err == nil {
		t.Fatal("a server that never answers was accepted")
	}
	if r.installed() != "v1.0.0" || r.serving() != "v1.0.0" {
		t.Fatalf("installed %s, serving %q", r.installed(), r.serving())
	}
	r.clean()
}

func TestFailedRestoreIsFinishedLater(t *testing.T) {
	r := newUpdateRig(t)
	r.build(brand.Name, "v1.0.0")
	r.start()
	// Another process takes the port as the new server fails, so the old one
	// cannot come back either.
	port := os.Getenv(brand.EnvPrefix() + "PORT")
	broken := r.script(".broken", "v1.0.1")
	blocker := make(chan net.Listener, 1)
	go func() {
		for {
			if listener, err := net.Listen("tcp", "127.0.0.1:"+port); err == nil {
				blocker <- listener
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	err := applyUpdate(t.Context(), broken, r.target, r.data, io.Discard)
	listener := <-blocker
	if err == nil || !strings.Contains(err.Error(), "previous server did not start") {
		listener.Close()
		t.Skipf("the port was not taken in time: %v", err)
	}
	listener.Close()
	if err := applyUpdate(t.Context(), r.target, r.target, r.data, io.Discard); err != nil {
		t.Fatal(err)
	}
	if r.installed() != "v1.0.0" || r.serving() != "v1.0.0" {
		t.Fatalf("installed %s, serving %q", r.installed(), r.serving())
	}
	r.clean()
}

func TestRestartKeepsTheServersEnvironment(t *testing.T) {
	r := newUpdateRig(t)
	r.build(brand.Name, "v1.0.0")
	r.start()
	port := os.Getenv(brand.EnvPrefix() + "PORT")
	// The upgrading session does not have the port the server was started on.
	t.Setenv(brand.EnvPrefix()+"PORT", "1")
	if err := applyUpdate(t.Context(), r.build(".staged", "v1.0.1"), r.target, r.data, io.Discard); err != nil {
		t.Fatal(err)
	}
	record, active, err := managedServer(t.Context(), r.data)
	if err != nil || !active || !strings.HasSuffix(record.Origin, ":"+port) {
		t.Fatalf("restarted at %q (%v)", record.Origin, err)
	}
}
