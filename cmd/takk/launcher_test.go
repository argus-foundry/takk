package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
)

// pluginVersion is the version the launcher installs: the plugin manifest's.
func pluginVersion(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginDir, ".claude-plugin/plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Version string }
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Version == "" {
		t.Fatalf("plugin manifest version: %q (%v)", manifest.Version, err)
	}
	return manifest.Version
}

// launcherRig runs plugin/scripts/board-cli.sh against a fake home, a fake
// release server (curl), a fake uname and optionally a fake Go, with only the
// system tools the launcher needs on PATH.
type launcherRig struct {
	t        *testing.T
	home     string
	bin      string // the PATH directory
	release  string // files the fake curl serves
	log      string // fake curl and go calls
	version  string
	launcher string
	env      []string
}

func newLauncherRig(t *testing.T, osName, arch string) *launcherRig {
	t.Helper()
	root := t.TempDir()
	r := &launcherRig{
		t:       t,
		home:    filepath.Join(root, "home"),
		bin:     filepath.Join(root, "path"),
		release: filepath.Join(root, "release"),
		log:     filepath.Join(root, "calls.log"),
		version: pluginVersion(t),
	}
	for _, dir := range []string{r.home, r.bin, r.release} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	if r.launcher, err = filepath.Abs(filepath.Join(pluginDir, "scripts/board-cli.sh")); err != nil {
		t.Fatal(err)
	}
	// Link only the tools the launcher uses, so a Go or takk elsewhere on the
	// host PATH cannot leak into the test.
	for _, tool := range []string{"sh", "cat", "sed", "head", "awk", "mkdir", "rm", "mv", "chmod", "dirname", "grep", "find", "sha256sum", "shasum", "perl"} {
		if path, err := exec.LookPath(tool); err == nil {
			if err := os.Symlink(path, filepath.Join(r.bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.write(filepath.Join(r.bin, "uname"), `#!/bin/sh
case "$1" in
    -s) printf '%s\n' "$FAKE_OS" ;;
    -m) printf '%s\n' "$FAKE_ARCH" ;;
    *) exit 2 ;;
esac
`)
	r.write(filepath.Join(r.bin, "curl"), `#!/bin/sh
out=
while [ $# -gt 1 ]; do
    if [ "$1" = -o ]; then out=$2; shift; fi
    shift
done
printf 'curl %s\n' "$1" >> "$FAKE_LOG"
file=$FAKE_RELEASE/${1##*/}
case "$1" in "$FAKE_BASE"/*) ;; *) exit 22 ;; esac
[ -f "$file" ] || exit 22
cat "$file" > "$out"
`)
	r.env = []string{
		"HOME=" + r.home,
		"PATH=" + r.bin,
		"FAKE_OS=" + osName,
		"FAKE_ARCH=" + arch,
		"FAKE_LOG=" + r.log,
		"FAKE_RELEASE=" + r.release,
		"FAKE_BASE=https://github.com/argus-foundry/" + brand.Name + "/releases/download/v" + r.version,
		"XDG_CONFIG_HOME=" + filepath.Join(r.home, ".config"),
		brand.EnvPrefix() + "DATA_DIR=",
	}
	return r
}

func (r *launcherRig) write(path, body string) {
	r.t.Helper()
	if err := os.WriteFile(path, []byte(body), 0755); err != nil {
		r.t.Fatal(err)
	}
}

// fakeCLI is a takk binary that reports version and echoes its arguments. Its
// apply-update moves itself into place, as the real one does when no server
// runs; the real swap and restart are tested in update_test.go.
func fakeCLI(version, label string) string {
	return fmt.Sprintf("#!/bin/sh\ncase \"$1\" in\n--version) printf '%%s\\n' '%s v%s' ;;\napply-update) printf 'apply %%s\\n' \"$2\" >>\"${FAKE_LOG:-/dev/null}\"; [ \"$0\" -ef \"$2\" ] || mv -f \"$0\" \"$2\" ;;\n*) printf '%s %%s\\n' \"$*\" ;;\nesac\n", brand.Name, version, label)
}

// publish puts a release asset and its checksums entry on the fake server.
func (r *launcherRig) publish(asset, body string, sum string) {
	r.t.Helper()
	r.write(filepath.Join(r.release, asset), body)
	if sum == "" {
		digest := sha256.Sum256([]byte(body))
		sum = hex.EncodeToString(digest[:])
	}
	sums := filepath.Join(r.release, "checksums.txt")
	f, err := os.OpenFile(sums, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", sum, asset)
}

// withGo installs a fake go that records its environment and builds a fake CLI.
func (r *launcherRig) withGo() {
	r.write(filepath.Join(r.bin, "go"), `#!/bin/sh
printf 'go %s GOBIN=%s GOPATH=%s GOMODCACHE=%s GOCACHE=%s GOFLAGS=%s\n' "$*" "$GOBIN" "$GOPATH" "$GOMODCACHE" "$GOCACHE" "$GOFLAGS" >> "$FAKE_LOG"
[ "$1" = install ] || exit 2
cat > "$GOBIN/`+brand.Name+`" <<'EOF'
`+fakeCLI(r.version, "built")+`EOF
chmod 755 "$GOBIN/`+brand.Name+`"
`)
}

func (r *launcherRig) managed() string {
	return filepath.Join(r.home, "."+brand.Name, "bin", brand.Name)
}

func (r *launcherRig) run(args ...string) (string, error) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), r.launcher, args...)
	cmd.Dir = r.home
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r *launcherRig) calls() []string {
	r.t.Helper()
	f, err := os.Open(r.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	for s := bufio.NewScanner(f); s.Scan(); {
		lines = append(lines, s.Text())
	}
	return lines
}

// binDir lists the managed bin folder, so a test can catch leftover temp files.
func (r *launcherRig) binDir() []string {
	r.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(r.managed()))
	if err != nil {
		r.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestLauncherDetectsPlatform(t *testing.T) {
	for _, tc := range []struct{ os, arch, asset string }{
		{"Darwin", "arm64", "darwin-arm64"},
		{"Darwin", "x86_64", "darwin-amd64"},
		{"Linux", "x86_64", "linux-amd64"},
		{"Linux", "amd64", "linux-amd64"},
		{"Linux", "aarch64", "linux-arm64"},
		{"Linux", "arm64", "linux-arm64"},
	} {
		t.Run(tc.os+"/"+tc.arch, func(t *testing.T) {
			r := newLauncherRig(t, tc.os, tc.arch)
			asset := brand.Name + "-" + tc.asset
			r.publish(asset, fakeCLI(r.version, "downloaded"), "")
			out, err := r.run("quickstart", "--no-browser")
			if err != nil || !strings.HasSuffix(out, "downloaded quickstart --no-browser") {
				t.Fatalf("quickstart: %q (%v)", out, err)
			}
			base := "https://github.com/argus-foundry/" + brand.Name + "/releases/download/v" + r.version + "/"
			want := []string{"curl " + base + asset, "curl " + base + "checksums.txt"}
			if got := r.calls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatalf("requests = %q, want %q", got, want)
			}
			if names := r.binDir(); len(names) != 1 || names[0] != brand.Name {
				t.Fatalf("managed bin folder holds %q", names)
			}
			info, err := os.Stat(r.managed())
			if err != nil || info.Mode().Perm()&0100 == 0 {
				t.Fatalf("managed binary is not executable: %v", err)
			}
		})
	}
}

func TestLauncherUnsupportedPlatformFallsBackToGo(t *testing.T) {
	for _, tc := range []struct{ os, arch string }{{"FreeBSD", "amd64"}, {"Linux", "riscv64"}} {
		t.Run(tc.os+"/"+tc.arch, func(t *testing.T) {
			r := newLauncherRig(t, tc.os, tc.arch)
			r.withGo()
			out, err := r.run("quickstart")
			if err != nil || !strings.HasSuffix(out, "built quickstart") {
				t.Fatalf("quickstart: %q (%v)", out, err)
			}
			for _, call := range r.calls() {
				if strings.HasPrefix(call, "curl ") {
					t.Fatalf("downloaded for an unsupported platform: %q", call)
				}
			}
		})
	}
}

func TestLauncherGoFallbackStaysInManagedFolder(t *testing.T) {
	r := newLauncherRig(t, "Linux", "x86_64") // nothing published: the download fails
	r.withGo()
	r.env = append(r.env, "GOFLAGS=-mod=mod")
	out, err := r.run("quickstart")
	if err != nil || !strings.HasSuffix(out, "built quickstart") {
		t.Fatalf("quickstart: %q (%v)", out, err)
	}
	var install string
	for _, call := range r.calls() {
		if strings.HasPrefix(call, "go ") {
			install = call
		}
	}
	root := filepath.Join(r.home, "."+brand.Name)
	pattern := regexp.MustCompile(`^go install github\.com/argus-foundry/` + brand.Name + `/cmd/` + brand.Name + `@v` + regexp.QuoteMeta(r.version) +
		` GOBIN=` + regexp.QuoteMeta(filepath.Join(root, "bin")) + `/\.[^ /]+` +
		` GOPATH=` + regexp.QuoteMeta(filepath.Join(root, "go")) +
		` GOMODCACHE=` + regexp.QuoteMeta(filepath.Join(root, "go", "pkg", "mod")) +
		` GOCACHE=` + regexp.QuoteMeta(filepath.Join(root, "go", "cache")) +
		` GOFLAGS=-mod=mod -modcacherw$`)
	if !pattern.MatchString(install) {
		t.Fatalf("go fallback = %q", install)
	}
	if _, err := os.Stat(filepath.Join(r.home, "go")); !os.IsNotExist(err) {
		t.Fatalf("the fallback touched ~/go: %v", err)
	}
	if names := r.binDir(); len(names) != 1 || names[0] != brand.Name {
		t.Fatalf("managed bin folder holds %q", names)
	}
}

func TestLauncherRejectsChecksumMismatch(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	asset := brand.Name + "-darwin-arm64"
	r.publish(asset, fakeCLI(r.version, "tampered"), strings.Repeat("0", 64))
	if err := os.MkdirAll(filepath.Dir(r.managed()), 0700); err != nil {
		t.Fatal(err)
	}
	old := fakeCLI("0.0.1", "old")
	r.write(r.managed(), old)

	// Without Go, the existing binary stays and quickstart continues on it.
	out, err := r.run("quickstart")
	if err != nil || !strings.Contains(out, "checksum") || !strings.HasSuffix(out, "old quickstart") {
		t.Fatalf("checksum mismatch without Go: %q (%v)", out, err)
	}
	if body, _ := os.ReadFile(r.managed()); string(body) != old {
		t.Fatal("a binary with a bad checksum replaced the managed one")
	}
	if names := r.binDir(); len(names) != 1 {
		t.Fatalf("managed bin folder holds %q", names)
	}

	// With Go, it falls back to building the same version.
	r.withGo()
	if out, err := r.run("quickstart"); err != nil || !strings.HasSuffix(out, "built quickstart") {
		t.Fatalf("checksum mismatch with Go: %q (%v)", out, err)
	}
}

func TestLauncherRejectsWrongVersionAsset(t *testing.T) {
	r := newLauncherRig(t, "Linux", "x86_64")
	r.publish(brand.Name+"-linux-amd64", fakeCLI("0.0.1", "stale"), "")
	out, err := r.run("quickstart")
	if err == nil || !strings.Contains(out, "did not report v"+r.version) {
		t.Fatalf("wrong-version asset: %q (%v)", out, err)
	}
	if names := r.binDir(); len(names) != 0 {
		t.Fatalf("managed bin folder holds %q", names)
	}
}

// The checksum lookup must pick the line for this platform's file, including
// a binary-mode "*name" entry, not just the first line.
func TestLauncherMatchesChecksumByFileName(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "x86_64")
	asset := brand.Name + "-darwin-amd64"
	body := fakeCLI(r.version, "picked")
	digest := sha256.Sum256([]byte(body))
	r.publish(brand.Name+"-darwin-arm64", fakeCLI(r.version, "decoy"), "")
	r.publish(brand.Name+"-darwin-amd64-extra", body, strings.Repeat("1", 64))
	r.publish("*"+asset, body, hex.EncodeToString(digest[:]))
	if err := os.Rename(filepath.Join(r.release, "*"+asset), filepath.Join(r.release, asset)); err != nil {
		t.Fatal(err)
	}
	if out, err := r.run("quickstart"); err != nil || !strings.HasSuffix(out, "picked quickstart") {
		t.Fatalf("binary-mode checksum entry: %q (%v)", out, err)
	}
}

func TestLauncherReusesAndUpgradesManagedBinary(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	r.publish(brand.Name+"-darwin-arm64", fakeCLI(r.version, "new"), "")
	if err := os.MkdirAll(filepath.Dir(r.managed()), 0700); err != nil {
		t.Fatal(err)
	}
	r.write(r.managed(), fakeCLI(r.version, "current"))
	if out, err := r.run("quickstart"); err != nil || out != "current quickstart" || len(r.calls()) != 0 {
		t.Fatalf("matching version: %q (%v), calls %q", out, err, r.calls())
	}
	r.write(r.managed(), fakeCLI("0.0.1", "old"))
	if out, err := r.run("quickstart"); err != nil || !strings.HasSuffix(out, "new quickstart") {
		t.Fatalf("upgrade: %q (%v)", out, err)
	}
	if names := r.binDir(); len(names) != 1 || names[0] != brand.Name {
		t.Fatalf("managed bin folder holds %q", names)
	}
}

func TestLauncherWithoutDownloadOrGo(t *testing.T) {
	r := newLauncherRig(t, "Linux", "aarch64")
	out, err := r.run("quickstart")
	if err == nil {
		t.Fatalf("quickstart succeeded: %q", out)
	}
	for _, want := range []string{"v" + r.version, "linux-arm64", "Install Go from https://go.dev/dl/"} {
		if !strings.Contains(out, want) {
			t.Errorf("message %q lacks %q", out, want)
		}
	}
	if _, err := os.Stat(r.managed()); !os.IsNotExist(err) {
		t.Fatalf("a failed install left a binary: %v", err)
	}
}

func TestLauncherOtherCommandsStayOffline(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	if out, err := r.run("open"); err == nil || !strings.Contains(out, "Run the quickstart skill") || len(r.calls()) != 0 {
		t.Fatalf("no CLI: %q (%v), calls %q", out, err, r.calls())
	}
	r.write(filepath.Join(r.bin, brand.Name), fakeCLI(r.version, "path"))
	if out, err := r.run("mcp"); err != nil || out != "path mcp" {
		t.Fatalf("CLI on PATH: %q (%v)", out, err)
	}
	if err := os.MkdirAll(filepath.Dir(r.managed()), 0700); err != nil {
		t.Fatal(err)
	}
	r.write(r.managed(), fakeCLI(r.version, "managed"))
	if out, err := r.run("mcp"); err != nil || out != "managed mcp" {
		t.Fatalf("managed CLI: %q (%v)", out, err)
	}
	if calls := r.calls(); len(calls) != 0 {
		t.Fatalf("a non-quickstart launch reached the network: %q", calls)
	}
}

// Claude Code starts the MCP server before quickstart can run and does not
// retry a failed one, so a fresh install has to serve from the first launch.
func TestLauncherFirstMCPLaunchInstalls(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	// Echo standard input, so the test sees that provisioning left it alone.
	// Its --version reads standard input too, as any provisioning step might.
	body := strings.Replace(fakeCLI(r.version, "new"), "case \"$1\" in\n--version) ", "case \"$1\" in\nmcp) cat ;;\n--version) cat >/dev/null; ", 1)
	r.publish(brand.Name+"-darwin-arm64", body, "")
	cmd := exec.CommandContext(t.Context(), r.launcher, "mcp")
	cmd.Dir, cmd.Env = r.home, r.env
	cmd.Stdin = strings.NewReader("request\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil || string(stdout) != "request\n" {
		t.Fatalf("first launch: stdout %q, stderr %q (%v)", stdout, stderr.String(), err)
	}
	if r.managedBody() != body || len(r.binDir()) != 1 {
		t.Fatalf("managed bin folder holds %q", r.binDir())
	}
}

func TestLauncherFirstMCPLaunchCannotInstall(t *testing.T) {
	r := newLauncherRig(t, "Linux", "aarch64")
	out, err := r.run("mcp")
	if err == nil || !strings.Contains(out, "v"+r.version) || !strings.Contains(out, "/reload-plugins") {
		t.Fatalf("offline first launch: %q (%v)", out, err)
	}
	if names := r.binDir(); len(names) != 0 {
		t.Fatalf("managed bin folder holds %q", names)
	}
}

func TestLauncherDisabledPluginDoesNotInstall(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	r.publish(brand.Name+"-darwin-arm64", fakeCLI(r.version, "new"), "")
	r.env = append(r.env, brand.EnvPrefix()+"PLUGIN_DISABLED=1")
	if out, err := r.run("mcp"); err == nil || len(r.calls()) != 0 {
		t.Fatalf("disabled launch: %q (%v), calls %q", out, err, r.calls())
	}
}

func TestLauncherQuickstartInCheckoutRunsScript(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	if err := os.MkdirAll(filepath.Join(r.home, "cmd", brand.Name), 0700); err != nil {
		t.Fatal(err)
	}
	r.write(filepath.Join(r.home, "go.mod"), "module github.com/argus-foundry/"+brand.Name+"\n")
	r.write(filepath.Join(r.home, "quickstart.sh"), "#!/bin/sh\nprintf 'script %s\\n' \"$*\"\n")
	if out, err := r.run("quickstart", "--no-browser"); err != nil || out != "script --offer-service=false --no-browser" {
		t.Fatalf("checkout quickstart: %q (%v)", out, err)
	}
	if _, err := os.Stat(r.managed()); !os.IsNotExist(err) || len(r.calls()) != 0 {
		t.Fatalf("checkout quickstart installed a managed binary: %v %q", err, r.calls())
	}
}

// The plugin installs the release that matches its own version, so the
// manifest must move with every release.
func TestPluginVersionMatchesNewestRelease(t *testing.T) {
	raw, err := os.ReadFile("../../RELEASE.md")
	if err != nil {
		t.Fatal(err)
	}
	notes := string(raw)
	if i := strings.Index(notes, "\n## Release notes\n"); i >= 0 {
		notes = notes[i:]
	} else {
		t.Fatal("RELEASE.md has no release notes section")
	}
	newest := regexp.MustCompile(`(?m)^### v(\d+\.\d+\.\d+)$`).FindStringSubmatch(notes)
	if newest == nil {
		t.Fatal("no release-notes version")
	}
	if got := pluginVersion(t); got != newest[1] {
		t.Fatalf("plugin version %s, newest release notes v%s", got, newest[1])
	}
}

// The launcher downloads <name>-<os>-<arch>; make dist must publish every
// platform it detects.
func TestDistBuildsEveryLauncherPlatform(t *testing.T) {
	makefile, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	workflow, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64"} {
		if !strings.Contains(string(makefile), platform) {
			t.Errorf("make dist does not build %s", platform)
		}
	}
	for _, want := range []string{"make dist VERSION=", "plugin/.claude-plugin/plugin.json", "checksums.txt"} {
		if !strings.Contains(string(workflow), want) {
			t.Errorf("release workflow lacks %q", want)
		}
	}
}

func TestLauncherReadsRecordedCLIFromNewOrLegacyDataDir(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	record := func(dir, label string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		cli := filepath.Join(dir, label+"-cli")
		r.write(cli, fakeCLI(r.version, label))
		r.write(filepath.Join(dir, "cli-path"), cli+"\n")
	}
	record(filepath.Join(r.home, "Library", "Application Support", brand.Name), "legacy")
	if out, err := r.run("mcp"); err != nil || out != "legacy mcp" {
		t.Fatalf("before the move: %q (%v)", out, err)
	}
	record(filepath.Join(r.home, "."+brand.Name, "data"), "moved")
	if out, err := r.run("mcp"); err != nil || out != "moved mcp" {
		t.Fatalf("after the move: %q (%v)", out, err)
	}
}

// waitFor polls for the launcher's background upgrade.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// installed puts a managed binary in place and records it, as quickstart does.
func (r *launcherRig) installed(version, label string) (data string) {
	r.t.Helper()
	data = filepath.Join(r.home, "."+brand.Name, "data")
	for _, dir := range []string{filepath.Dir(r.managed()), data} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			r.t.Fatal(err)
		}
	}
	r.write(r.managed(), fakeCLI(version, label))
	r.write(filepath.Join(data, "cli-path"), r.managed()+"\n")
	return data
}

func (r *launcherRig) managedBody() string {
	body, _ := os.ReadFile(r.managed())
	return string(body)
}

func TestLauncherMCPFollowsThePlugin(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	r.installed("0.0.1", "old")
	r.publish(brand.Name+"-darwin-arm64", fakeCLI(r.version, "new"), "")
	// This session starts on the installed CLI without waiting.
	out, err := r.run("mcp")
	if err != nil || (out != "old mcp" && out != "new mcp") {
		t.Fatalf("mcp: %q (%v)", out, err)
	}
	waitFor(t, "the upgrade", func() bool { return r.managedBody() == fakeCLI(r.version, "new") })
	waitFor(t, "a clean bin folder", func() bool { return len(r.binDir()) == 1 })
	var applied bool
	for _, call := range r.calls() {
		applied = applied || call == "apply "+r.managed()
	}
	if !applied {
		t.Fatalf("the swap did not go through apply-update: %q", r.calls())
	}
}

func TestLauncherMCPKeepsTheOldBinaryAndRecordsAFailedUpgrade(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	data := r.installed("0.0.1", "old") // nothing is published and there is no Go
	if out, err := r.run("mcp"); err != nil || out != "old mcp" {
		t.Fatalf("mcp: %q (%v)", out, err)
	}
	var line []byte
	waitFor(t, "the error", func() bool {
		line, _ = os.ReadFile(filepath.Join(data, "update-error"))
		return len(line) > 0
	})
	if !strings.HasPrefix(string(line), "v"+r.version+" ") || strings.Count(string(line), "\n") != 1 {
		t.Fatalf("update-error = %q", line)
	}
	if r.managedBody() != fakeCLI("0.0.1", "old") {
		t.Fatal("a failed upgrade changed the binary")
	}
	waitFor(t, "a clean bin folder", func() bool { return len(r.binDir()) == 1 })
}

func TestLauncherMCPLeavesCurrentNewerAndForeignInstallsAlone(t *testing.T) {
	newer := "99.0.0"
	for name, setup := range map[string]func(r *launcherRig) (want string){
		"current": func(r *launcherRig) string { r.installed(r.version, "current"); return "current mcp" },
		"newer":   func(r *launcherRig) string { r.installed(newer, "newer"); return "newer mcp" },
		"disabled": func(r *launcherRig) string {
			r.installed("0.0.1", "old")
			r.env = append(r.env, brand.EnvPrefix()+"PLUGIN_DISABLED=True")
			return "old mcp"
		},
		"checkout": func(r *launcherRig) string {
			data := r.installed("0.0.1", "old")
			cli := filepath.Join(r.home, "checkout-cli")
			r.write(cli, fakeCLI("0.0.1", "checkout"))
			r.write(filepath.Join(data, "cli-path"), cli+"\n")
			return "checkout mcp"
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newLauncherRig(t, "Darwin", "arm64")
			want := setup(r)
			if out, err := r.run("mcp"); err != nil || out != want {
				t.Fatalf("mcp: %q (%v)", out, err)
			}
			// The decision to upgrade is made before the launcher runs the CLI,
			// and a started upgrade creates its log at once.
			if _, err := os.Stat(filepath.Join(r.home, "."+brand.Name, "data", "update.log")); !os.IsNotExist(err) || len(r.calls()) != 0 {
				t.Fatalf("an upgrade started: %v %q", err, r.calls())
			}
		})
	}
}

func TestLauncherMCPFinishesAnInterruptedSwap(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	data := r.installed(r.version, "current")
	r.write(filepath.Join(data, "update-pending"), `{"running":true}`)
	if _, err := r.run("mcp"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "apply-update", func() bool { return slices.Contains(r.calls(), "apply "+r.managed()) })
}

func TestLauncherQuickstartKeepsANewerBinary(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	r.installed("99.0.0", "newer")
	if out, err := r.run("quickstart"); err != nil || out != "newer quickstart" || len(r.calls()) != 0 {
		t.Fatalf("newer binary: %q (%v), calls %q", out, err, r.calls())
	}
}

// refusingCLI is a release whose apply-update fails, as when its server does
// not start.
func refusingCLI(version string) string {
	return strings.Replace(fakeCLI(version, "new"), "apply-update) ", "apply-update) printf 'refused\\n' >>\"$FAKE_LOG\"; exit 1; ", 1)
}

func TestLauncherDoesNotRetryAFailedSwap(t *testing.T) {
	for _, command := range []string{"mcp", "quickstart"} {
		t.Run(command, func(t *testing.T) {
			r := newLauncherRig(t, "Darwin", "arm64")
			data := r.installed("0.0.1", "old")
			r.publish(brand.Name+"-darwin-arm64", refusingCLI(r.version), "")
			r.write(filepath.Join(r.bin, "go"), "#!/bin/sh\nprintf 'go %s\\n' \"$*\" >>\"$FAKE_LOG\"\nexit 1\n")
			if _, err := r.run(command); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the refusal and cleanup", func() bool {
				return slices.Contains(r.calls(), "refused") && len(r.binDir()) == 1
			})
			if command == "mcp" {
				waitFor(t, "the error", func() bool {
					line, _ := os.ReadFile(filepath.Join(data, "update-error"))
					return strings.HasPrefix(string(line), "v"+r.version+" the new binary")
				})
				// The next session leaves the failed release alone for a while.
				before := len(r.calls())
				if out, err := r.run("mcp"); err != nil || out != "old mcp" || len(r.calls()) != before {
					t.Fatalf("retried: %q (%v) %q", out, err, r.calls())
				}
			}
			for _, call := range r.calls() {
				if strings.HasPrefix(call, "go ") {
					t.Fatalf("fell back to Go after a failed swap: %q", r.calls())
				}
			}
		})
	}
}

func TestLauncherQuickstartRepairsABrokenBinary(t *testing.T) {
	r := newLauncherRig(t, "Darwin", "arm64")
	r.installed("0.0.1", "old")
	r.write(r.managed(), "#!/bin/sh\nexit 126\n")
	r.publish(brand.Name+"-darwin-arm64", fakeCLI(r.version, "new"), "")
	if out, err := r.run("quickstart"); err != nil || !strings.HasSuffix(out, "new quickstart") {
		t.Fatalf("repair: %q (%v)", out, err)
	}
}
