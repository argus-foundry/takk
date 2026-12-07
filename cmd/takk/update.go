package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/release"
	"github.com/argus-foundry/takk/internal/server"
	"golang.org/x/sys/unix"
)

const previousSuffix = ".previous"

// pendingSwap is the marker's content: what to restart if a swap is killed.
type pendingSwap struct {
	Running bool `json:"running"`
	Launchd bool `json:"launchd"`
	// Env is the environment the server ran with; nil for a server older
	// than this record, which restarts with the caller's.
	Env map[string]string `json:"env"`
}

// swapTimeout bounds replacing the binary and restarting, and again restoring.
var swapTimeout = time.Minute

// binaryVersion asks a board CLI which release it is.
func binaryVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%s did not run: %w", path, err)
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), brand.Name+" ")
	if !ok {
		return "", fmt.Errorf("%s is not the board CLI", path)
	}
	return version, nil
}

func sameFile(a, b string) bool {
	left, errA := os.Stat(a)
	right, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(left, right)
}

func (record serverRecord) version(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, record.Origin+"/healthz", nil)
	if err != nil {
		return "", err
	}
	res, err := localClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent || res.Header.Get(instanceHeader) != record.instance() {
		return "", errors.New("local server did not confirm its identity")
	}
	return res.Header.Get(server.VersionHeader), nil
}

// staleServer reports a running server for dir that is on an older release
// than want and that target is meant to serve. A stopped server stays stopped,
// and a launchd job that runs another binary belongs to that installation.
func staleServer(ctx context.Context, dir, target, want string) (pendingSwap, error) {
	var found pendingSwap
	record, active, err := managedServer(ctx, dir)
	if err != nil || !active {
		return found, err
	}
	version, err := record.version(ctx)
	if err != nil {
		return found, fmt.Errorf("the running server did not answer: %w", err)
	}
	if !release.Newer(want, version) {
		return found, nil
	}
	if record.Launchd {
		agent, err := localAgent()
		if err != nil {
			return found, err
		}
		installed, binary, err := agentInstallation(agent)
		if err != nil || installed != dir || !sameFile(binary, target) {
			return found, err
		}
	}
	return pendingSwap{Running: true, Launchd: record.Launchd, Env: record.Env}, nil
}

// startServer starts binary as the server for dir, the way the previous one
// ran, and waits for it to answer.
func startServer(ctx context.Context, dir, binary string, how pendingSwap) (serverRecord, error) {
	if how.Launchd {
		agent, err := localAgent()
		if err != nil {
			return serverRecord{}, err
		}
		return startAgent(ctx, agent, dir)
	}
	cmd, exited, err := spawnServer(binary, dir, how.Env)
	if err != nil {
		return serverRecord{}, err
	}
	record, err := waitForServer(ctx, dir, nil, exited, false)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	return record, err
}

func stopServer(ctx context.Context, dir string, launchd bool) error {
	if !launchd {
		return stopDetached(ctx, dir)
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	return stopAgent(ctx, agent, dir)
}

// restartServer stops the server if one runs, starts binary and checks that it
// serves want.
func restartServer(ctx context.Context, dir, binary, want string, how pendingSwap) error {
	_, active, err := managedServer(ctx, dir)
	if err != nil {
		return err
	}
	if active {
		if err := stopServer(ctx, dir, how.Launchd); err != nil {
			return err
		}
	}
	record, err := startServer(ctx, dir, binary, how)
	if err != nil {
		return err
	}
	version, err := record.version(ctx)
	if err != nil {
		return err
	}
	if release.Valid(want) && version != want {
		return fmt.Errorf("the restarted server reports %s", version)
	}
	return nil
}

// restartOlderServer replaces a running server that is on an older release
// than this binary. The caller holds the lifecycle lock.
func restartOlderServer(ctx context.Context, dir string, out io.Writer) error {
	if !release.Valid(embed.Version) {
		return nil
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	how, err := staleServer(ctx, dir, binary, embed.Version)
	if err != nil || !how.Running {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), swapTimeout)
	defer cancel()
	if err := restartServer(ctx, dir, binary, embed.Version, how); err != nil {
		return fmt.Errorf("could not restart the server on %s: %w", embed.Version, err)
	}
	_, err = fmt.Fprintf(out, "Restarted the server on %s.\n", embed.Version)
	return err
}

// applyUpdate puts staged in place of target and restarts an older server. It
// ends with the new binary serving, or with the previous binary and server
// back. With staged equal to target it finishes an interrupted swap. A target
// that is already at least as new is kept.
func applyUpdate(ctx context.Context, staged, target, dir string, out io.Writer) (err error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	// The binary can serve several data directories, so lock it too.
	bin, err := os.Open(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer bin.Close()
	if err := unix.Flock(int(bin.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	// From here neither the time spent waiting nor Ctrl-C may stop the swap
	// halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), swapTimeout)
	defer cancel()

	installed, err := binaryVersion(ctx, target)
	if err != nil {
		return err
	}
	want, swap := installed, false
	if !sameFile(staged, target) {
		incoming, err := binaryVersion(ctx, staged)
		if err != nil {
			return err
		}
		if swap = release.Newer(incoming, installed) || !release.Valid(installed); swap {
			want = incoming
		} else if err := os.Remove(staged); err != nil {
			return err
		}
	}

	marker := filepath.Join(dir, release.PendingFile)
	previous := target + previousSuffix
	var how, interrupted pendingSwap
	raw, readErr := os.ReadFile(marker)
	// swapped says that previous holds the binary to go back to.
	swapped := readErr == nil
	if swapped {
		_ = json.Unmarshal(raw, &interrupted)
	}
	// restore puts the previous binary and server back after a failure.
	restore := func(cause error) error {
		// The failure may be that time ran out, so restoring gets its own.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), swapTimeout)
		defer cancel()
		if _, active, _ := managedServer(ctx, dir); active && how.Running {
			cause = errors.Join(cause, stopServer(ctx, dir, how.Launchd))
		}
		if _, statErr := os.Stat(previous); swapped && statErr == nil {
			cause = errors.Join(cause, os.Rename(previous, target))
		}
		down := false
		if how.Running {
			if _, startErr := startServer(ctx, dir, target, how); startErr != nil {
				cause = errors.Join(cause, fmt.Errorf("the previous server did not start: %w", startErr))
				down = true
			}
		}
		// A server that should be running and is not keeps the marker, so the
		// next launch starts it.
		if !down {
			_ = os.Remove(marker)
		}
		_ = release.RecordFailure(dir, want, cause.Error())
		return fmt.Errorf("could not update to %s, so %s is still in use: %w", want, brand.Name, cause)
	}

	if how, err = staleServer(ctx, dir, target, want); err != nil {
		// Nothing has changed yet, so there is nothing to restore.
		_ = release.RecordFailure(dir, want, err.Error())
		return fmt.Errorf("could not update to %s, so %s is unchanged: %w", want, brand.Name, err)
	}
	if !how.Running && interrupted.Running {
		if _, active, _ := managedServer(ctx, dir); !active {
			how = interrupted
		}
	}
	if swap || how.Running {
		raw, err = json.Marshal(how)
		if err != nil {
			return restore(err)
		}
		if err := os.WriteFile(marker, raw, 0600); err != nil {
			return restore(err)
		}
	}
	if swap {
		if err := os.Remove(previous); err != nil && !errors.Is(err, os.ErrNotExist) {
			return restore(err)
		}
		if err := os.Link(target, previous); err != nil {
			return restore(err)
		}
		if err := os.Rename(staged, target); err != nil {
			return restore(err)
		}
		swapped = true
	}
	if how.Running {
		if err := restartServer(ctx, dir, target, want, how); err != nil {
			return restore(err)
		}
	}
	for _, path := range []string{marker, previous} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if version, _ := release.Failure(dir); !release.Newer(version, want) {
		release.ClearFailure(dir)
	}
	if swap {
		fmt.Fprintf(out, "Installed %s %s at %s.\n", brand.Name, want, target)
	}
	if how.Running {
		fmt.Fprintf(out, "Restarted the server on %s.\n", want)
	}
	return nil
}

// applyUpdateCommand is run by the staged binary, from the plugin launcher or
// the update command. It is not listed in the help.
func applyUpdateCommand(args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" apply-update", flag.ContinueOnError)
	flags.SetOutput(errOut)
	dataDir := flags.String("data-dir", "", "data directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("apply-update needs the binary to replace")
	}
	// A closing session must not stop the swap halfway: leave its process
	// group and ignore its signals.
	_, _ = unix.Setsid()
	signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	target, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return applyUpdate(ctx, executable, target, dir, out)
}

// updateNoticeCommand is the one command the update notice shows.
func updateNoticeCommand(binary, dir string) string {
	command := shellQuote(binary)
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(binary, home+string(os.PathSeparator)); ok && plainPath.MatchString(rest) {
			command = "~/" + rest
		}
	}
	if command == shellQuote(binary) && plainPath.MatchString(binary) {
		command = binary
	}
	command += " update"
	if standard, err := config.DefaultDataDir(); err == nil && standard != dir {
		command += " --data-dir " + shellQuote(dir)
	}
	return command
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// updater holds what the update command reaches outside the process.
type updater struct {
	source  release.Source
	current string
	binary  string
	// apply runs the staged binary's apply-update.
	apply func(ctx context.Context, staged, target, dir string, out, errOut io.Writer) error
	// pluginVersion is the installed Claude Code plugin's, or "".
	pluginVersion func(context.Context) string
}

func newUpdater() (updater, error) {
	binary, err := os.Executable()
	if err != nil {
		return updater{}, err
	}
	if resolved, err := filepath.EvalSymlinks(binary); err == nil {
		binary = resolved
	}
	return updater{
		source: release.GitHub(), current: embed.Version, binary: binary,
		apply: func(ctx context.Context, staged, target, dir string, out, errOut io.Writer) error {
			cmd := exec.Command(staged, "apply-update", "--data-dir", dir, target)
			cmd.Stdout, cmd.Stderr = out, errOut
			return cmd.Run()
		},
		pluginVersion: installedPluginVersion,
	}, nil
}

func installedPluginVersion(ctx context.Context) string {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, claude, "plugin", "list", "--json").Output()
	if err != nil {
		return ""
	}
	var plugins []struct{ ID, Version string }
	if json.Unmarshal(raw, &plugins) != nil {
		return ""
	}
	// With several scopes, report the oldest: that one still needs updating.
	var oldest string
	for _, plugin := range plugins {
		version := "v" + plugin.Version
		if plugin.ID == brand.Name+"@"+brand.Name && release.Valid(version) && (oldest == "" || release.Newer(oldest, version)) {
			oldest = version
		}
	}
	return oldest
}

// checkoutDir returns the checkout whose quickstart built binary, or "".
func checkoutDir(binary string) string {
	binDir := filepath.Dir(binary)
	if filepath.Base(binDir) != "bin" {
		return ""
	}
	root := filepath.Dir(binDir)
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return ""
	}
	if info, err := os.Stat(filepath.Join(root, "cmd", brand.Name)); err != nil || !info.IsDir() {
		return ""
	}
	return root
}

func updateCommand(ctx context.Context, args []string, out, errOut io.Writer) error {
	u, err := newUpdater()
	if err != nil {
		return err
	}
	return u.run(ctx, args, out, errOut)
}

func (u updater) run(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" update", flag.ContinueOnError)
	flags.SetOutput(errOut)
	checkOnly := flags.Bool("check", false, "only report whether a newer release exists")
	dataDir := flags.String("data-dir", "", "data directory")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("update takes no positional arguments")
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	checkout := checkoutDir(u.binary)
	if checkout == "" && !release.Valid(u.current) {
		fmt.Fprintf(out, "This %s is a local build without a release version, so there is nothing to compare. Update its source and rebuild it.\n", brand.Name)
		return nil
	}
	lookup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	latest, err := u.source.LatestVersion(lookup)
	switch {
	case checkout != "":
		if err == nil {
			fmt.Fprintf(out, "The latest release is %s. This checkout is %s.\n", latest, u.current)
		}
		fmt.Fprintf(out, "A checkout updates from its source:\n  cd %s && git pull && ./quickstart.sh && ./stop.sh && ./start.sh\n", shellQuote(checkout))
	case err != nil:
		return fmt.Errorf("could not check for a new release: %w", err)
	case !release.Newer(latest, u.current):
		var done bytes.Buffer
		if _, statErr := os.Stat(dir); !*checkOnly && statErr == nil {
			// A server started before the binary was replaced is still old.
			if err := applyUpdate(ctx, u.binary, u.binary, dir, &done); err != nil {
				return err
			}
		}
		if done.Len() == 0 {
			fmt.Fprintf(out, "%s %s is up to date.\n", brand.Name, u.current)
		} else {
			fmt.Fprintf(out, "%s %s was already installed. %s", brand.Name, u.current, done.String())
		}
	case *checkOnly:
		fmt.Fprintf(out, "%s %s is available. You have %s. Run %s update to install it.\n", brand.Name, latest, u.current, shellQuote(u.binary))
	default:
		fmt.Fprintf(out, "Updating %s from %s to %s.\n", brand.Name, u.current, latest)
		staged := filepath.Join(filepath.Dir(u.binary), "."+brand.Name+".update."+strconv.Itoa(os.Getpid()))
		defer os.Remove(staged)
		if err := u.source.Download(ctx, latest, runtime.GOOS, runtime.GOARCH, staged); err != nil {
			return fmt.Errorf("could not download %s, so %s is unchanged: %w. To build it with Go instead, run go install github.com/%s/cmd/%s@%s",
				latest, u.current, err, release.Repository, brand.Name, latest)
		}
		if got, err := binaryVersion(ctx, staged); err != nil || got != latest {
			return fmt.Errorf("the downloaded binary does not report %s, so %s is unchanged", latest, u.current)
		}
		// The line below says what happened, so drop the progress lines.
		if err := u.apply(ctx, staged, u.binary, dir, io.Discard, errOut); err != nil {
			return fmt.Errorf("the update to %s failed: %w", latest, err)
		}
		var restarted string
		if record, active, err := managedServer(ctx, dir); err == nil && active {
			if version, err := record.version(ctx); err == nil && version == latest {
				restarted = " and restarted the server"
			}
		}
		fmt.Fprintf(out, "Updated %s %s → %s%s.\n", brand.Name, u.current, latest, restarted)
	}
	if latest != "" {
		if plugin := u.pluginVersion(ctx); release.Newer(latest, plugin) {
			fmt.Fprintf(out, "The Claude Code plugin is %s. Update it too:\n  claude plugin update %s@%s\nThen run /reload-plugins in Claude Code.\n", plugin, brand.Name, brand.Name)
		}
	}
	return nil
}
