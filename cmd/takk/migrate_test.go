package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/service"
)

var errCrash = errors.New("simulated crash")

type moveRig struct {
	t       *testing.T
	home    string
	legacy  string
	target  string
	agent   service.Agent
	loaded  bool
	calls   []string
	mu      sync.Mutex
	started []string // "agent <dir>" or "detached <dir>"
}

func newMoveRig(t *testing.T) *moveRig {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv(brand.EnvPrefix()+"DATA_DIR", "")
	t.Setenv(brand.EnvPrefix()+"CONFIG", "")
	legacy, err := config.LegacyDataDir()
	if err != nil {
		t.Fatal(err)
	}
	target, err := config.DefaultDataDir()
	if err != nil {
		t.Fatal(err)
	}
	r := &moveRig{t: t, home: home, legacy: legacy, target: target}
	r.agent = service.NewAgent(home, 501, func(_ context.Context, args ...string) ([]byte, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.calls = append(r.calls, args[0])
		switch args[0] {
		case "print":
			if r.loaded {
				return nil, nil
			}
			return []byte("Could not find service"), errors.New("exit status 113")
		case "bootout":
			r.loaded = false
		case "bootstrap":
			r.loaded = true
		}
		return nil, nil
	})
	return r
}

func (r *moveRig) move(step func(string) error) (*dataMove, *bytes.Buffer) {
	r.t.Helper()
	var out bytes.Buffer
	m, err := newDataMove(&r.agent, &out)
	if err != nil {
		r.t.Fatal(err)
	}
	m.step = step
	m.now = func() time.Time { return time.Date(2026, 12, 7, 1, 2, 3, 0, time.UTC) }
	m.startAgent = func(_ context.Context, _ *service.Agent, dir string) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.started = append(r.started, "agent "+dir)
		return nil
	}
	m.startDetached = func(_ context.Context, cfg config.Config) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.started = append(r.started, "detached "+cfg.DataDir)
		return nil
	}
	return m, &out
}

// seed writes a legacy data directory with a database, settings, credentials,
// a theme and the runtime files that must not move.
func (r *moveRig) seed() {
	r.t.Helper()
	write := func(rel, body string, mode fs.FileMode) {
		path := filepath.Join(r.legacy, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			r.t.Fatal(err)
		}
	}
	write("config.toml", "port = 7399\n", 0600)
	write("tokens/demo.token", "secret\n", 0600)
	write("local/reviewer.token", "reviewer\n", 0600)
	write("themes/reading-room.toml", "name = \"Reading room\"\n", 0644)
	write("cli-path", "/bin/true\n", 0600)
	write("server.log", "log line\n", 0600)
	write("quickstart.lock", "", 0600)
	write("serve.lock", "", 0600)
	write(serverPIDFile, "{}", 0600)
	db, err := openDatabase(filepath.Join(r.legacy, "board.sqlite"))
	if err != nil {
		r.t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		"CREATE TABLE items (id INTEGER PRIMARY KEY, subject TEXT)",
		"CREATE TABLE boards (id INTEGER PRIMARY KEY, name TEXT)",
		"INSERT INTO items (subject) VALUES ('one'), ('two'), ('three')",
		"INSERT INTO boards (name) VALUES ('main')",
	} {
		if _, err := db.Exec(statement); err != nil {
			r.t.Fatal(err)
		}
	}
}

// snapshot maps each regular file under dir to its digest and mode.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			files[rel+"/"] = info.Mode().Perm().String()
			return nil
		}
		digest, err := fileDigest(path)
		files[rel] = digest + " " + info.Mode().Perm().String()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func movable(files map[string]string) map[string]string {
	out := map[string]string{}
	for rel, value := range files {
		if !notCopied[rel] {
			out[rel] = value
		}
	}
	return out
}

func (r *moveRig) backups() []string {
	matches, _ := filepath.Glob(r.legacy + backupInfix + "*")
	return matches
}

// checkMoved asserts the final state after a completed move.
func (r *moveRig) checkMoved(before map[string]string) {
	r.t.Helper()
	got := snapshot(r.t, r.target)
	want := movable(before)
	if len(got) != len(want) {
		r.t.Fatalf("moved files:\n%v\nwant:\n%v", got, want)
	}
	for rel, value := range want {
		if got[rel] != value {
			r.t.Errorf("%s = %q, want %q", rel, got[rel], value)
		}
	}
	if exists(r.legacy) {
		r.t.Error("the legacy folder is still in place")
	}
	if backups := r.backups(); len(backups) != 1 {
		r.t.Fatalf("backups = %q", backups)
	} else if kept := movable(snapshot(r.t, backups[0])); len(kept) != len(want) {
		r.t.Errorf("backup holds %d entries, the original held %d", len(kept), len(want))
	} else {
		for rel, value := range want {
			if kept[rel] != value {
				r.t.Errorf("backup %s = %q, want %q", rel, kept[rel], value)
			}
		}
	}
	root := filepath.Dir(r.target)
	for _, leftover := range []string{stagingDirName, moveStateFile, filepath.Join("data", verifiedMarker)} {
		if exists(filepath.Join(root, leftover)) {
			r.t.Errorf("%s was left behind", leftover)
		}
	}
}

func TestDefaultDataDirIsInProductFolder(t *testing.T) {
	r := newMoveRig(t)
	dir, err := config.DataDir("")
	if err != nil || dir != filepath.Join(r.home, "."+brand.Name, "data") {
		t.Fatalf("default data dir = %q (%v)", dir, err)
	}
	t.Setenv(brand.EnvPrefix()+"DATA_DIR", r.legacy)
	if dir, _ := config.DataDir(""); dir != r.legacy {
		t.Fatalf("override = %q", dir)
	}
}

func TestDataMoveFreshInstallDoesNothing(t *testing.T) {
	r := newMoveRig(t)
	m, out := r.move(nil)
	if err := m.run(t.Context()); err != nil || out.Len() != 0 {
		t.Fatalf("fresh install: %v %q", err, out)
	}
	if exists(filepath.Dir(r.target)) || len(r.backups()) != 0 {
		t.Fatal("a fresh install created folders")
	}
}

func TestDataMoveCopiesVerifiesAndKeepsBackup(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	before := snapshot(t, r.legacy)
	m, out := r.move(nil)
	if err := m.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.checkMoved(before)
	backup := r.legacy + backupInfix + "20261207-010203"
	if !strings.Contains(out.String(), r.target) || !strings.Contains(out.String(), backup) {
		t.Fatalf("message %q does not name %s and %s", out, r.target, backup)
	}
	if len(r.started) != 0 {
		t.Fatalf("restarted %q with nothing running", r.started)
	}
	// Idempotent: a second run is the fast path and changes nothing.
	again, out := r.move(nil)
	if err := again.run(t.Context()); err != nil || out.Len() != 0 {
		t.Fatalf("second run: %v %q", err, out)
	}
	r.checkMoved(before)
}

func TestDataMoveResumesAfterEveryStep(t *testing.T) {
	for _, step := range []string{"stopped", "copied", "verified", "backed-up", "switched", "retargeted"} {
		t.Run(step, func(t *testing.T) {
			r := newMoveRig(t)
			r.seed()
			if err := r.agent.Write("/opt/takk/bin/"+brand.Name, r.legacy, map[string]string{brand.EnvPrefix() + "PORT": "7399"}); err != nil {
				t.Fatal(err)
			}
			r.loaded = true
			before := snapshot(t, r.legacy)
			m, _ := r.move(func(name string) error {
				if name == step {
					return errCrash
				}
				return nil
			})
			err := m.run(t.Context())
			if !errors.Is(err, errCrash) {
				t.Fatalf("crash at %s: %v", step, err)
			}
			var failed *moveError
			intact := errors.As(err, &failed) && failed.legacyIntact
			if wantIntact := step == "stopped" || step == "copied" || step == "verified"; intact != wantIntact || exists(r.legacy) != wantIntact {
				t.Fatalf("after %s: legacy intact reported %v, present %v", step, intact, exists(r.legacy))
			}
			resumed, _ := r.move(nil)
			if err := resumed.run(t.Context()); err != nil {
				t.Fatalf("resume after %s: %v", step, err)
			}
			r.checkMoved(before)
			if dir, binary, err := r.agent.Installation(); err != nil || dir != r.target || binary != "/opt/takk/bin/"+brand.Name {
				t.Fatalf("LaunchAgent after resume: %q %q %v", dir, binary, err)
			}
			if overrides, _ := r.agent.Overrides(); overrides[brand.EnvPrefix()+"PORT"] != "7399" {
				t.Fatalf("LaunchAgent lost its port override: %v", overrides)
			}
			if len(r.started) != 1 || r.started[0] != "agent "+r.target {
				t.Fatalf("restarts after resume: %q", r.started)
			}
		})
	}
}

func TestDataMoveVerificationFailureKeepsLegacy(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	before := snapshot(t, r.legacy)
	m, _ := r.move(func(name string) error {
		if name == "copied" {
			return os.WriteFile(filepath.Join(r.target+"/../"+stagingDirName, "config.toml"), []byte("port = 1\n"), 0600)
		}
		return nil
	})
	err := m.run(t.Context())
	var failed *moveError
	if err == nil || !errors.As(err, &failed) || !failed.legacyIntact || !strings.Contains(err.Error(), "config.toml") {
		t.Fatalf("verification failure: %v", err)
	}
	after := snapshot(t, r.legacy)
	for rel, value := range before {
		if after[rel] != value {
			t.Errorf("legacy %s changed", rel)
		}
	}
	if exists(r.target) || exists(filepath.Join(filepath.Dir(r.target), stagingDirName)) || len(r.backups()) != 0 {
		t.Fatal("a failed verification left a target, staging folder or backup")
	}
}

func TestCompareDatabasesCatchesMissingRows(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	copied := t.TempDir()
	if err := copyTree(r.legacy, filepath.Join(copied, "data")); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(r.legacy, "board.sqlite")
	dst := filepath.Join(copied, "data", "board.sqlite")
	if err := compareDatabases(src, dst); err != nil {
		t.Fatalf("identical copy: %v", err)
	}
	db, err := openDatabase(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM items WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := compareDatabases(src, dst); err == nil || !strings.Contains(err.Error(), "items") {
		t.Fatalf("missing row: %v", err)
	}
}

func TestDataMoveConcurrentMovers(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	before := snapshot(t, r.legacy)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		m, _ := r.move(nil)
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = m.run(t.Context())
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("mover %d: %v", i, err)
		}
	}
	r.checkMoved(before)
}

func TestDataMoveStopsAndRestartsDetachedServer(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	for _, name := range []string{serverPIDFile, "serve.lock"} {
		if err := os.Remove(filepath.Join(r.legacy, name)); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, r.legacy)
	cfg := config.Defaults(r.legacy)
	lock, err := lockFile(t.Context(), filepath.Join(r.legacy, "serve.lock"), false)
	if err != nil || lock == nil {
		t.Fatalf("serve lock: %v", err)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	record, err := registerServer(cfg, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(instanceHeader, record.instance())
		w.WriteHeader(http.StatusNoContent)
	})
	stopped := false
	record.install(mux, func() {
		stopped = true
		_ = os.Remove(filepath.Join(r.legacy, serverPIDFile))
		_ = lock.Close()
	})
	m, _ := r.move(nil)
	if err := m.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !stopped {
		t.Fatal("the legacy server was not stopped before the copy")
	}
	r.checkMoved(before)
	if len(r.started) != 1 || r.started[0] != "detached "+r.target {
		t.Fatalf("restarts: %q", r.started)
	}
	for _, call := range r.calls {
		if call == "bootout" || call == "bootstrap" {
			t.Fatalf("touched launchd without a LaunchAgent: %q", r.calls)
		}
	}
}

func TestDataMoveRetargetsInstalledButUnloadedAgent(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	if err := r.agent.Write("/opt/takk/bin/"+brand.Name, r.legacy, nil); err != nil {
		t.Fatal(err)
	}
	m, out := r.move(nil)
	if err := m.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if dir, _, _ := r.agent.Installation(); dir != r.target {
		t.Fatalf("LaunchAgent names %q", dir)
	}
	raw, _ := os.ReadFile(r.agent.Path)
	if !strings.Contains(string(raw), filepath.Join(r.target, service.LogFile)) || strings.Contains(string(raw), r.legacy+"/") {
		t.Fatalf("plist log paths not moved:\n%s", raw)
	}
	if len(r.started) != 0 || !strings.Contains(out.String(), "Updated the LaunchAgent") {
		t.Fatalf("an unloaded agent was started (%q) or not reported (%q)", r.started, out)
	}
}

func TestDataDirFlagDetection(t *testing.T) {
	for args, want := range map[string]bool{
		"--data-dir /x": true, "-data-dir=/x": true, "--data-dir=/x": true,
		"--no-browser": false, "-- --data-dir": false, "": false,
	} {
		if got := hasDataDirFlag(strings.Fields(args)); got != want {
			t.Errorf("hasDataDirFlag(%q) = %v", args, got)
		}
	}
}

func TestMigrationSkipsExplicitDataDir(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	t.Setenv(brand.EnvPrefix()+"DATA_DIR", r.legacy)
	if err := migrateDefaultDataDir(t.Context(), nil, &bytes.Buffer{}); err != nil || !exists(r.legacy) || exists(r.target) {
		t.Fatalf("explicit data dir moved data: %v", err)
	}
}

func TestFailedMoveRestartsOnLegacy(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	m, _ := r.move(nil)
	if err := os.MkdirAll(m.root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := m.saveState(moveState{AgentLoaded: true}); err != nil {
		t.Fatal(err)
	}
	m.restoreLegacy(t.Context())
	if len(r.started) != 1 || r.started[0] != "agent "+r.legacy || exists(filepath.Join(m.root, moveStateFile)) {
		t.Fatalf("restart after a failed move: %q", r.started)
	}
}
