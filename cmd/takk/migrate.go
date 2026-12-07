package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/service"
	_ "modernc.org/sqlite"
)

// The one-time move of the pre-v1.2.2 default data directory into the
// product folder. See openspec/specs/persistent-local-service.
const (
	moveLockFile   = ".data-move.lock"
	moveStateFile  = ".data-move.json"
	stagingDirName = ".data.staging"
	verifiedMarker = ".move-verified"
	backupInfix    = ".moved-"
	reappearInfix  = ".reappeared-"
	moveFailedFile = ".data-move-failed"
)

// retryAfter spaces repeated attempts after a failed move, so a lasting
// problem does not stop and restart the server on every command. Quickstart
// always retries.
const retryAfter = time.Hour

// legacyLockWait bounds the wait for another command on the legacy folder.
var legacyLockWait = 15 * time.Second

// Runtime files that belong to the old location and are not copied.
var notCopied = map[string]bool{"quickstart.lock": true, "serve.lock": true, serverPIDFile: true}

type dataMove struct {
	legacy, root, target, staging string

	agent  *service.Agent
	errOut io.Writer
	now    func() time.Time

	// Restarts after the switch. Tests replace them.
	startAgent    func(context.Context, *service.Agent, string) error
	startDetached func(context.Context, config.Config) error

	// retry ignores the back-off after a failed attempt.
	retry bool

	// step, when set, runs after each named step. A non-nil error stops the
	// move there, as a crash would.
	step func(name string) error
}

// moveState survives an interruption, so a resumed move restarts what the
// first attempt stopped.
type moveState struct {
	AgentLoaded bool `json:"agent_loaded"`
	Detached    bool `json:"detached"`
}

// moveError reports whether the legacy folder is still intact and usable.
type moveError struct {
	err          error
	legacyIntact bool
}

func (e *moveError) Error() string { return e.err.Error() }
func (e *moveError) Unwrap() error { return e.err }

func newDataMove(agent *service.Agent, errOut io.Writer) (*dataMove, error) {
	legacy, err := config.LegacyDataDir()
	if err != nil {
		return nil, err
	}
	root, err := config.HomeDir()
	if err != nil {
		return nil, err
	}
	return &dataMove{
		legacy:  legacy,
		root:    root,
		target:  filepath.Join(root, "data"),
		staging: filepath.Join(root, stagingDirName),
		agent:   agent,
		errOut:  errOut,
		now:     time.Now,
		startAgent: func(ctx context.Context, agent *service.Agent, dir string) error {
			_, err := startAgent(ctx, agent, dir)
			return err
		},
		startDetached: func(ctx context.Context, cfg config.Config) error {
			_, _, err := ensureServer(ctx, cfg)
			return err
		},
	}, nil
}

// migrateDefaultDataDir runs before every command that uses the default data
// directory. It returns an error only when the command must not run, because
// the data is between locations; other failures fall back to the legacy
// folder with a warning.
func migrateDefaultDataDir(ctx context.Context, command string, args []string, errOut io.Writer) error {
	if os.Getenv(brand.EnvPrefix()+"DATA_DIR") != "" || hasDataDirFlag(args) {
		return nil
	}
	agent, err := localAgent()
	if err != nil {
		fmt.Fprintf(errOut, "Could not check for board data to move: %v\n", err)
		return nil
	}
	move, err := newDataMove(agent, errOut)
	if err != nil {
		return nil
	}
	if command == "uninstall" {
		// Uninstall removes an installation as it is; it never moves data
		// first. Point it at the legacy folder while that holds the data.
		if !exists(move.target) && exists(move.legacy) {
			return os.Setenv(brand.EnvPrefix()+"DATA_DIR", move.legacy)
		}
		return nil
	}
	move.retry = command == "quickstart"
	err = move.run(ctx)
	var failed *moveError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failed) && failed.legacyIntact:
		fmt.Fprintf(errOut, "Could not move board data from %s to %s: %v. Using %s for now.\n", move.legacy, move.target, err, move.legacy)
		if err := os.Setenv(brand.EnvPrefix()+"DATA_DIR", move.legacy); err != nil {
			return err
		}
		move.restoreLegacy(ctx)
		return nil
	default:
		return fmt.Errorf("moving board data to %s did not finish: %w. Run the command again to complete it", move.target, err)
	}
}

func hasDataDirFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		name := strings.TrimLeft(arg, "-")
		if strings.HasPrefix(arg, "-") && (name == "data-dir" || strings.HasPrefix(name, "data-dir=")) {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (m *dataMove) agentNamesLegacy() (string, bool) {
	dir, binary, err := agentInstallation(m.agent)
	return binary, err == nil && dir == m.legacy
}

// settled is the lock-free fast path taken on every run after the move.
func (m *dataMove) settled() bool {
	if !exists(m.target) {
		return !exists(m.legacy) && !exists(m.staging)
	}
	_, named := m.agentNamesLegacy()
	return !named && !exists(filepath.Join(m.root, moveStateFile))
}

func (m *dataMove) run(ctx context.Context) error {
	if m.settled() {
		return nil
	}
	if err := os.MkdirAll(m.root, 0700); err != nil {
		return &moveError{err: err, legacyIntact: true}
	}
	lock, err := lockFile(ctx, filepath.Join(m.root, moveLockFile), true)
	if err != nil {
		return &moveError{err: err, legacyIntact: true}
	}
	defer lock.Close()
	switch {
	case exists(m.target):
		return m.restore(ctx)
	case m.reappeared():
		// The legacy folder was already kept as a backup, so one present now
		// was recreated afterwards, for example by a LaunchAgent or an older
		// CLI. Never discard the verified copy: set the new folder aside.
		if exists(m.legacy) {
			if err := m.stopLegacy(ctx, nil); err != nil {
				return err
			}
			aside := m.legacy + reappearInfix + m.now().UTC().Format("20060102-150405")
			if err := os.Rename(m.legacy, aside); err != nil {
				return err
			}
			fmt.Fprintf(m.errOut, "%s reappeared after an interrupted move. It is kept at %s.\n", m.legacy, aside)
		}
		return m.finish(ctx, "")
	case exists(m.legacy):
		// Includes a verified copy whose legacy folder was never renamed: the
		// legacy folder may have changed since, so copy it again.
		if !m.retry {
			if info, err := os.Stat(filepath.Join(m.root, moveFailedFile)); err == nil && m.now().Sub(info.ModTime()) < retryAfter {
				return &moveError{err: errors.New("the last attempt failed recently; quickstart retries now"), legacyIntact: true}
			}
		}
		err := m.move(ctx)
		var failed *moveError
		if errors.As(err, &failed) && failed.legacyIntact {
			_ = writeSynced(filepath.Join(m.root, moveFailedFile), []byte(err.Error()+"\n"))
		} else if err == nil {
			_ = os.Remove(filepath.Join(m.root, moveFailedFile))
		}
		return err
	case exists(m.staging):
		if backups, _ := filepath.Glob(m.legacy + backupInfix + "*"); len(backups) != 0 {
			return fmt.Errorf("%s holds an unverified copy and the board data is in %s. Move that backup back to %s and run the command again",
				m.staging, backups[len(backups)-1], m.legacy)
		}
		return os.RemoveAll(m.staging)
	default:
		return nil
	}
}

// reappeared reports a verified staging folder whose legacy folder is
// already a backup. The marker names the backup the move was about to make.
func (m *dataMove) reappeared() bool {
	raw, err := os.ReadFile(filepath.Join(m.staging, verifiedMarker))
	if err != nil {
		return false
	}
	backup := strings.TrimSpace(string(raw))
	return backup != "" && (exists(backup) || !exists(m.legacy))
}

func (m *dataMove) markerBackup() string {
	raw, _ := os.ReadFile(filepath.Join(m.staging, verifiedMarker))
	return strings.TrimSpace(string(raw))
}

// stopLegacy stops a loaded LaunchAgent and a detached server that serve the
// legacy folder, recording what it stopped in state when state is non-nil.
func (m *dataMove) stopLegacy(ctx context.Context, state *moveState) error {
	if _, named := m.agentNamesLegacy(); named {
		loaded, err := m.agent.Loaded(ctx)
		if err != nil {
			return err
		}
		if loaded != "" {
			if state != nil {
				state.AgentLoaded = true
				if err := m.saveState(*state); err != nil {
					return err
				}
			}
			if err := stopAgent(ctx, m.agent, m.legacy); err != nil {
				return fmt.Errorf("stop the LaunchAgent: %w", err)
			}
		}
	}
	if record, active, err := managedServer(ctx, m.legacy); err == nil && active && !record.Launchd {
		if state != nil {
			state.Detached = true
			if err := m.saveState(*state); err != nil {
				return err
			}
		}
		if err := stopDetached(ctx, m.legacy); err != nil {
			return fmt.Errorf("stop the server: %w", err)
		}
	}
	return nil
}

func (m *dataMove) checkpoint(name string) error {
	if m.step == nil {
		return nil
	}
	return m.step(name)
}

func (m *dataMove) move(ctx context.Context) error {
	intact := func(err error) error { return &moveError{err: err, legacyIntact: true} }
	// Another command may hold the legacy folder, for example a quickstart
	// waiting at a prompt. Give up and use the legacy folder this time.
	wait, cancel := context.WithTimeout(ctx, legacyLockWait)
	legacyLock, err := lockFile(wait, filepath.Join(m.legacy, "quickstart.lock"), true)
	cancel()
	if err != nil {
		return intact(fmt.Errorf("another command is using %s: %w", m.legacy, err))
	}
	defer legacyLock.Close()

	// Fail before stopping anything when a file cannot be read.
	if err := readableTree(m.legacy); err != nil {
		return intact(err)
	}
	state := m.loadState()
	if err := m.stopLegacy(ctx, &state); err != nil {
		return intact(err)
	}
	wait, cancel = context.WithTimeout(ctx, 10*time.Second)
	serveLock, err := lockFile(wait, filepath.Join(m.legacy, "serve.lock"), true)
	cancel()
	if err != nil {
		return intact(fmt.Errorf("a server is still using %s: %w", m.legacy, err))
	}
	defer serveLock.Close()
	// Writers that do not use the server lock, such as init, token or an
	// older CLI, still take the database's own write lock. Hold it from
	// before the copy until the legacy folder is a backup.
	writeLock, err := holdWriteLock(ctx, (config.Config{DataDir: m.legacy}).DatabasePath())
	if err != nil {
		return intact(fmt.Errorf("lock the database: %w", err))
	}
	defer writeLock()
	if err := m.checkpoint("stopped"); err != nil {
		return intact(err)
	}

	if err := os.RemoveAll(m.staging); err != nil {
		return intact(err)
	}
	if err := copyTree(m.legacy, m.staging); err != nil {
		os.RemoveAll(m.staging)
		return intact(fmt.Errorf("copy: %w", err))
	}
	if err := m.checkpoint("copied"); err != nil {
		return intact(err)
	}
	if err := verifyCopy(m.legacy, m.staging); err != nil {
		os.RemoveAll(m.staging)
		return intact(fmt.Errorf("verify the copy: %w", err))
	}
	if err := syncTree(m.staging); err != nil {
		os.RemoveAll(m.staging)
		return intact(err)
	}
	backup := m.legacy + backupInfix + m.now().UTC().Format("20060102-150405")
	if err := writeSynced(filepath.Join(m.staging, verifiedMarker), []byte(backup+"\n")); err != nil {
		os.RemoveAll(m.staging)
		return intact(err)
	}
	if err := errors.Join(syncDir(m.staging), syncDir(m.root)); err != nil {
		return intact(err)
	}
	if err := m.checkpoint("verified"); err != nil {
		return intact(err)
	}

	if err := os.Rename(m.legacy, backup); err != nil {
		return intact(fmt.Errorf("keep %s as a backup: %w", m.legacy, err))
	}
	writeLock()
	if err := syncDir(filepath.Dir(m.legacy)); err != nil {
		return err
	}
	if err := m.checkpoint("backed-up"); err != nil {
		return err
	}
	return m.finish(ctx, backup)
}

// finish switches a verified staging folder into place, then restores the
// services.
func (m *dataMove) finish(ctx context.Context, backup string) error {
	if backup == "" {
		backup = m.markerBackup()
	}
	if err := os.Rename(m.staging, m.target); err != nil {
		return err
	}
	if err := syncDir(m.root); err != nil {
		return err
	}
	if err := m.checkpoint("switched"); err != nil {
		return err
	}
	if backup == "" || !exists(backup) {
		backup = m.latestBackup()
	}
	fmt.Fprintf(m.errOut, "Moved board data from %s to %s. The previous folder is kept at %s. Delete it once the board works.\n", m.legacy, m.target, backup)
	return m.restore(ctx)
}

// restore points a LaunchAgent that names the legacy folder at the new one
// and restarts whatever the move stopped. It is safe to repeat.
func (m *dataMove) restore(ctx context.Context) error {
	if err := os.Remove(filepath.Join(m.target, verifiedMarker)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	state := m.loadState()
	if binary, named := m.agentNamesLegacy(); named {
		// launchd keeps a loaded job's definition, so a rewritten plist only
		// takes effect after a bootout and a fresh bootstrap.
		loaded, err := m.agent.Loaded(ctx)
		if err != nil {
			return err
		}
		if loaded != "" {
			state.AgentLoaded = true
			if err := m.saveState(state); err != nil {
				return err
			}
			if err := m.agent.Stop(ctx); err != nil {
				return fmt.Errorf("stop the LaunchAgent: %w", err)
			}
		}
		overrides, err := m.agent.Overrides()
		if err != nil {
			return err
		}
		if err := m.agent.Replace(binary, m.target, overrides); err != nil {
			return fmt.Errorf("update the LaunchAgent: %w", err)
		}
		fmt.Fprintf(m.errOut, "Updated the LaunchAgent at %s to use %s.\n", m.agent.Path, m.target)
	}
	if err := m.checkpoint("retargeted"); err != nil {
		return err
	}
	var restartErr error
	if state.AgentLoaded {
		restartErr = m.startAgent(ctx, m.agent, m.target)
	} else if state.Detached {
		cfg, err := config.LoadFor(m.target)
		if err == nil {
			err = m.startDetached(ctx, cfg)
		}
		restartErr = err
	}
	if restartErr != nil {
		fmt.Fprintf(m.errOut, "The board data moved, but the server did not restart: %v. Start it again with the start command.\n", restartErr)
	}
	if err := os.Remove(filepath.Join(m.root, moveStateFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// restoreLegacy restarts what a failed move stopped, on the legacy folder.
func (m *dataMove) restoreLegacy(ctx context.Context) {
	state := m.loadState()
	var err error
	if state.AgentLoaded {
		err = m.startAgent(ctx, m.agent, m.legacy)
	} else if state.Detached {
		var cfg config.Config
		if cfg, err = config.LoadFor(m.legacy); err == nil {
			err = m.startDetached(ctx, cfg)
		}
	}
	if err != nil {
		fmt.Fprintf(m.errOut, "The server did not restart: %v. Start it again with the start command.\n", err)
	}
	_ = os.Remove(filepath.Join(m.root, moveStateFile))
}

// removeMoveBackups deletes the copies a data move kept, when dir is the
// default data directory, so deleting board data leaves none behind.
func removeMoveBackups(dir string, out io.Writer) error {
	target, err := config.DefaultDataDir()
	if err != nil || dir != target {
		return err
	}
	legacy, err := config.LegacyDataDir()
	if err != nil {
		return err
	}
	for _, infix := range []string{backupInfix, reappearInfix} {
		matches, _ := filepath.Glob(legacy + infix + "*")
		for _, backup := range matches {
			if err := os.RemoveAll(backup); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s.\n", backup)
		}
	}
	return nil
}

func (m *dataMove) latestBackup() string {
	matches, _ := filepath.Glob(m.legacy + backupInfix + "*")
	if len(matches) == 0 {
		return "(no backup found)"
	}
	sort.Strings(matches)
	return matches[len(matches)-1]
}

func (m *dataMove) loadState() moveState {
	var state moveState
	if raw, err := os.ReadFile(filepath.Join(m.root, moveStateFile)); err == nil {
		_ = json.Unmarshal(raw, &state)
	}
	return state
}

func (m *dataMove) saveState(state moveState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(m.root, moveStateFile), raw)
}

// holdWriteLock takes SQLite's write lock on the database, if there is one,
// and returns the function that releases it. Calling it twice is safe.
func holdWriteLock(ctx context.Context, path string) (func(), error) {
	if !exists(path) {
		return func() {}, nil
	}
	db, err := openDatabase(path)
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		db.Close()
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			conn.Close()
			db.Close()
		})
	}, nil
}

// readableTree fails on the first file the copy would not be able to read.
func readableTree(src string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || notCopied[rel] || !entry.Type().IsRegular() {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		return file.Close()
	})
}

// syncTree flushes every directory under root, root included, so the copied
// entries survive a power loss.
func syncTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		return syncDir(path)
	})
}

func writeSynced(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Sync(), file.Close())
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// copyTree copies directories, regular files and symbolic links with their
// permissions, leaving out the runtime files in notCopied.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if notCopied[rel] {
			return nil
		}
		out := filepath.Join(dst, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			if err := os.Mkdir(out, 0700); err != nil {
				return err
			}
			return os.Chmod(out, info.Mode().Perm())
		case entry.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, out)
		case entry.Type().IsRegular():
			return copyFile(path, out, info.Mode().Perm())
		default:
			return nil
		}
	})
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Chmod(mode), out.Sync(), out.Close())
}

// verifyCopy checks every copied regular file's digest and the database's
// integrity and per-table row counts.
func verifyCopy(src, dst string) error {
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || notCopied[rel] || !entry.Type().IsRegular() {
			return err
		}
		want, err := fileDigest(path)
		if err != nil {
			return err
		}
		got, err := fileDigest(filepath.Join(dst, rel))
		if err != nil {
			return err
		}
		if want != got {
			return fmt.Errorf("%s differs from the original", rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	database := (config.Config{DataDir: src}).DatabasePath()
	if !exists(database) {
		return nil
	}
	return compareDatabases(database, (config.Config{DataDir: dst}).DatabasePath())
}

func fileDigest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func openDatabase(path string) (*sql.DB, error) {
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(5000)"}
	return sql.Open("sqlite", dsn.String())
}

func compareDatabases(src, dst string) error {
	copied, err := openDatabase(dst)
	if err != nil {
		return err
	}
	defer copied.Close()
	var check string
	if err := copied.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil {
		return fmt.Errorf("database integrity check: %w", err)
	}
	if check != "ok" {
		return fmt.Errorf("database integrity check: %s", check)
	}
	original, err := openDatabase(src)
	if err != nil {
		return err
	}
	defer original.Close()
	want, err := tableCounts(original)
	if err != nil {
		return err
	}
	got, err := tableCounts(copied)
	if err != nil {
		return err
	}
	if len(want) != len(got) {
		return fmt.Errorf("database has %d tables, the original has %d", len(got), len(want))
	}
	for table, rows := range want {
		if got[table] != rows {
			return fmt.Errorf("table %s has %d rows, the original has %d", table, got[table], rows)
		}
	}
	return nil
}

func tableCounts(db *sql.DB) (map[string]int64, error) {
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, name)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(tables))
	for _, table := range tables {
		var count int64
		if err := db.QueryRow(`SELECT count(*) FROM "` + strings.ReplaceAll(table, `"`, `""`) + `"`).Scan(&count); err != nil {
			return nil, err
		}
		counts[table] = count
	}
	return counts, nil
}
