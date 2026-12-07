package main

import (
	"bytes"
	"context"
	"database/sql"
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
			resumed.retry = true // as quickstart; a real crash records no failure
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
	if err := migrateDefaultDataDir(t.Context(), "status", nil, &bytes.Buffer{}); err != nil || !exists(r.legacy) || exists(r.target) {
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

func TestDataMoveGivesUpWhileLegacyIsBusy(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	held, err := lockFile(t.Context(), filepath.Join(r.legacy, "quickstart.lock"), false)
	if err != nil || held == nil {
		t.Fatalf("hold the legacy lock: %v", err)
	}
	defer held.Close()
	legacyLockWait = 100 * time.Millisecond
	t.Cleanup(func() { legacyLockWait = 15 * time.Second })
	m, _ := r.move(nil)
	err = m.run(t.Context())
	var failed *moveError
	if !errors.As(err, &failed) || !failed.legacyIntact || exists(r.target) || len(r.backups()) != 0 {
		t.Fatalf("busy legacy folder: %v", err)
	}
}

// A crash after the legacy folder became a backup, then a login: launchd
// recreates the legacy folder empty. The verified copy must win.
func TestDataMoveSurvivesLegacyRecreatedAfterCrash(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	if err := r.agent.Write("/opt/takk/bin/"+brand.Name, r.legacy, nil); err != nil {
		t.Fatal(err)
	}
	r.loaded = true
	before := snapshot(t, r.legacy)
	m, _ := r.move(func(name string) error {
		if name == "backed-up" {
			return errCrash
		}
		return nil
	})
	if err := m.run(t.Context()); !errors.Is(err, errCrash) {
		t.Fatal(err)
	}
	// Login: launchd loads the old plist and serve recreates the folder.
	r.loaded = true
	if err := os.MkdirAll(r.legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.legacy, "config.toml"), []byte("# fresh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.calls = nil
	resumed, out := r.move(nil)
	if err := resumed.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	aside, _ := filepath.Glob(r.legacy + reappearInfix + "*")
	if len(aside) != 1 || !strings.Contains(out.String(), aside[0]) {
		t.Fatalf("recreated folder not set aside: %q %q", aside, out)
	}
	if err := os.RemoveAll(aside[0]); err != nil {
		t.Fatal(err)
	}
	r.checkMoved(before)
	if dir, _, _ := r.agent.Installation(); dir != r.target {
		t.Fatalf("LaunchAgent names %q", dir)
	}
	// The loaded job is booted out before its plist changes, then loaded fresh.
	if strings.Join(r.calls, " ") == "" || !strings.Contains(strings.Join(r.calls, " "), "bootout") {
		t.Fatalf("launchctl calls %q lack a bootout", r.calls)
	}
	if len(r.started) != 1 || r.started[0] != "agent "+r.target {
		t.Fatalf("restarts: %q", r.started)
	}
}

func TestDataMoveBlocksDatabaseWritersDuringCopy(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	var writeErr error
	m, _ := r.move(func(name string) error {
		if name == "copied" {
			dsn := "file:" + filepath.Join(r.legacy, "board.sqlite") + "?_pragma=busy_timeout(50)"
			db, err := sqlOpen(dsn)
			if err != nil {
				return err
			}
			defer db.Close()
			_, writeErr = db.Exec("INSERT INTO items (subject) VALUES ('late')")
		}
		return nil
	})
	if err := m.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if writeErr == nil {
		t.Fatal("a database writer committed during the copy")
	}
}

func TestDataMoveKeepsUnverifiedStagingWhenOnlyBackupHoldsData(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	m, _ := r.move(nil)
	backup := r.legacy + backupInfix + "20261207-010203"
	if err := os.MkdirAll(m.root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := copyTree(r.legacy, m.staging); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(r.legacy, backup); err != nil {
		t.Fatal(err)
	}
	err := m.run(t.Context())
	if err == nil || !strings.Contains(err.Error(), backup) || !exists(m.staging) || exists(r.target) {
		t.Fatalf("unverified staging with a backup: %v", err)
	}
}

func TestDataMoveBacksOffAfterFailureAndChecksReadabilityFirst(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	r := newMoveRig(t)
	r.seed()
	if err := r.agent.Write("/opt/takk/bin/"+brand.Name, r.legacy, nil); err != nil {
		t.Fatal(err)
	}
	r.loaded = true
	unreadable := filepath.Join(r.legacy, "tokens", "demo.token")
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0600) })
	m, _ := r.move(nil)
	err := m.run(t.Context())
	var failed *moveError
	if !errors.As(err, &failed) || !failed.legacyIntact || !strings.Contains(err.Error(), "demo.token") {
		t.Fatalf("unreadable file: %v", err)
	}
	for _, call := range r.calls {
		if call == "bootout" {
			t.Fatal("stopped the LaunchAgent before finding the unreadable file")
		}
	}
	again, _ := r.move(nil)
	if err := again.run(t.Context()); err == nil || !strings.Contains(err.Error(), "failed recently") {
		t.Fatalf("second attempt within the back-off: %v", err)
	}
	if err := os.Chmod(unreadable, 0600); err != nil {
		t.Fatal(err)
	}
	retry, _ := r.move(nil)
	retry.retry = true
	if err := retry.run(t.Context()); err != nil || !exists(r.target) {
		t.Fatalf("quickstart retry: %v", err)
	}
	if exists(filepath.Join(retry.root, moveFailedFile)) {
		t.Fatal("the failure record outlived a successful move")
	}
}

func TestUninstallUsesLegacyFolderWithoutMoving(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	if err := migrateDefaultDataDir(t.Context(), "uninstall", nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv(brand.EnvPrefix()+"DATA_DIR") != r.legacy || exists(r.target) {
		t.Fatalf("uninstall data dir %q", os.Getenv(brand.EnvPrefix()+"DATA_DIR"))
	}
}

func TestDeletingDataRemovesMoveBackups(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	m, _ := r.move(nil)
	if err := m.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := removeMoveBackups(r.target, &out); err != nil || len(r.backups()) != 0 || !strings.Contains(out.String(), "Removed") {
		t.Fatalf("backups after delete: %q %v", r.backups(), err)
	}
	r.seed()
	if err := removeMoveBackups(r.legacy, &out); err != nil || !exists(r.legacy) {
		t.Fatal("removed backups for a non-default data directory")
	}
}

func sqlOpen(dsn string) (*sql.DB, error) { return sql.Open("sqlite", dsn) }

// launchd caches a loaded job, so a crash after the switch followed by a login
// must lead to a bootout before the plist is rewritten and loaded again.
func TestDataMoveReloadsAJobLoadedFromTheOldPlist(t *testing.T) {
	r := newMoveRig(t)
	r.seed()
	if err := r.agent.Write("/opt/takk/bin/"+brand.Name, r.legacy, nil); err != nil {
		t.Fatal(err)
	}
	m, _ := r.move(func(name string) error {
		if name == "switched" {
			return errCrash
		}
		return nil
	})
	if err := m.run(t.Context()); !errors.Is(err, errCrash) {
		t.Fatal(err)
	}
	r.loaded = true // login loaded the plist that still names the old folder
	r.calls = nil
	resumed, _ := r.move(nil)
	if err := resumed.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(r.calls, " ")
	if !strings.Contains(calls, "bootout") || r.loaded {
		t.Fatalf("launchctl calls %q: the cached job was not booted out", calls)
	}
	if len(r.started) != 1 || r.started[0] != "agent "+r.target {
		t.Fatalf("restarts: %q", r.started)
	}
}
