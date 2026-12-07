package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/service"
	"golang.org/x/sys/unix"
)

const (
	serverPIDFile  = "server.pid"
	serverLogFile  = service.LogFile
	controlPath    = "/_local/stop"
	instanceHeader = "X-Board-Instance"
)

type serverRecord struct {
	PID     int    `json:"pid"`
	Origin  string `json:"origin"`
	Key     string `json:"key"`
	Config  string `json:"config"`
	Launchd bool   `json:"launchd,omitempty"`
	// Env lets an upgrade restart the server as it was started.
	Env map[string]string `json:"env"`
}

func configDigest(cfg config.Config) string {
	cfg.DataDir = ""
	cfg.Board = config.Ownership{Namespace: cfg.Board.Namespace}
	cfg.Kinds = nil
	cfg.Theme = "" // saved live from Settings, so a new theme is not an earlier-settings mismatch
	cfg.Setup = config.Setup{}
	cfg.UpdateCheck = false // read live; also absent from the digest of older releases
	cfg.EventRetention = config.Defaults("").EventRetention
	raw, _ := json.Marshal(cfg)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (record serverRecord) instance() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(record.Key)))
}

func (record serverRecord) browserOrigin(dir string) string {
	cfg, err := config.LoadFor(dir)
	if err == nil && configDigest(cfg) == record.Config {
		return cfg.ReviewOrigin()
	}
	origin, err := url.Parse(record.Origin)
	if err != nil || origin.Scheme != "http" {
		return record.Origin
	}
	origin.Host = net.JoinHostPort(brand.LocalHost(), origin.Port())
	return origin.String()
}

func (record serverRecord) install(mux *http.ServeMux, stop context.CancelFunc) {
	mux.HandleFunc("POST "+controlPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+record.Key)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		stop()
	})
}

func openPrivate(path string, flags int) (*os.File, error) {
	fd, err := unix.Open(path, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		file.Close()
		return nil, fmt.Errorf("%s must be a private regular file (mode 0600)", path)
	}
	return file, nil
}

func lockFile(ctx context.Context, path string, wait bool) (*os.File, error) {
	file, err := openPrivate(path, unix.O_RDWR|unix.O_CREAT)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			file.Close()
			return nil, err
		}
		if !wait {
			file.Close()
			return nil, nil
		}
		select {
		case <-ctx.Done():
			file.Close()
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func registerServer(cfg config.Config, origin string) (serverRecord, error) {
	record := serverRecord{PID: os.Getpid(), Origin: origin, Key: rand.Text(), Config: configDigest(cfg),
		Launchd: os.Getenv(brand.EnvPrefix()+"LAUNCHD") == "1", Env: serverSettingsEnv()}
	raw, err := json.Marshal(record)
	if err != nil {
		return serverRecord{}, err
	}
	root, err := os.OpenRoot(cfg.DataDir)
	if err != nil {
		return serverRecord{}, err
	}
	defer root.Close()
	if err := writePrivateFile(root, serverPIDFile, ".pid-"+strconv.Itoa(record.PID), string(raw)+"\n"); err != nil {
		return serverRecord{}, err
	}
	return record, nil
}

func readServer(dir string) (serverRecord, error) {
	file, err := openPrivate(filepath.Join(dir, serverPIDFile), unix.O_RDONLY)
	if err != nil {
		return serverRecord{}, err
	}
	defer file.Close()
	var record serverRecord
	if err := json.NewDecoder(io.LimitReader(file, 4096)).Decode(&record); err != nil {
		return serverRecord{}, errors.New("invalid server PID file")
	}
	origin, err := url.Parse(record.Origin)
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() != "127.0.0.1" ||
		origin.Port() == "" || origin.User != nil || origin.RequestURI() != "/" || origin.Fragment != "" ||
		record.PID <= 0 || len(record.Key) < 26 || len(record.Config) != 64 {
		return serverRecord{}, errors.New("invalid server PID file")
	}
	return record, nil
}

var localClient = &http.Client{
	Timeout:       time.Second,
	Transport:     &http.Transport{},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (record serverRecord) request(ctx context.Context, method, path string) error {
	req, err := http.NewRequestWithContext(ctx, method, record.Origin+path, nil)
	if err != nil {
		return err
	}
	if method == http.MethodPost {
		req.Header.Set("Authorization", "Bearer "+record.Key)
	}
	res, err := localClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent || (path == "/healthz" && res.Header.Get(instanceHeader) != record.instance()) {
		return errors.New("local server did not confirm its identity")
	}
	return nil
}

func managedServer(ctx context.Context, dir string) (serverRecord, bool, error) {
	lock, err := lockFile(ctx, filepath.Join(dir, "serve.lock"), false)
	if errors.Is(err, os.ErrNotExist) {
		return serverRecord{}, false, nil
	}
	if err != nil {
		return serverRecord{}, false, err
	}
	if lock != nil {
		lock.Close()
		return serverRecord{}, false, nil
	}
	record, err := readServer(dir)
	return record, true, err
}

func ensureServer(ctx context.Context, cfg config.Config) (serverRecord, bool, error) {
	agent, err := localAgent()
	if err != nil {
		return serverRecord{}, false, err
	}
	installed, _, err := agentInstallation(agent)
	if err != nil {
		return serverRecord{}, false, err
	}
	if installed == cfg.DataDir {
		record, err := startAgent(ctx, agent, cfg.DataDir)
		if err == nil && record.Config != configDigest(cfg) {
			return serverRecord{}, false, fmt.Errorf("the launchd server is using different settings. Check %s and %s",
				agent.Path, cfg.ConfigPath())
		}
		return record, false, err
	}
	_, running, err := managedServer(ctx, cfg.DataDir)
	if err != nil && !running {
		return serverRecord{}, false, err
	}
	var exited <-chan error
	if !running {
		binary, err := os.Executable()
		if err != nil {
			return serverRecord{}, false, err
		}
		if _, exited, err = spawnServer(binary, cfg.DataDir, nil); err != nil {
			return serverRecord{}, false, err
		}
	}
	record, err := waitForServer(ctx, cfg.DataDir, &cfg, exited, false)
	return record, err == nil && !running, err
}

// serverSettingsEnv are the product's environment variables, which configure a
// server. Credentials are left out.
func serverSettingsEnv() map[string]string {
	found := map[string]string{}
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, brand.EnvPrefix()) && !strings.Contains(key, "TOKEN") {
			found[key] = value
		}
	}
	return found
}

// serverEnviron is the caller's environment, with the product's variables
// replaced by those of the server being restarted when it recorded them.
func serverEnviron(env map[string]string) []string {
	if env == nil {
		return os.Environ()
	}
	var out []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, brand.EnvPrefix()) {
			out = append(out, entry)
		}
	}
	for key, value := range env {
		out = append(out, key+"="+value)
	}
	return out
}

// spawnServer starts a detached server and reports its exit.
func spawnServer(binary, dir string, env map[string]string) (*exec.Cmd, <-chan error, error) {
	log, err := openPrivate(filepath.Join(dir, serverLogFile), unix.O_WRONLY|unix.O_CREAT|unix.O_APPEND)
	if err != nil {
		return nil, nil, err
	}
	defer log.Close()
	cmd := exec.Command(binary, "serve")
	cmd.Env = append(serverEnviron(env), brand.EnvPrefix()+"DATA_DIR="+dir, brand.EnvPrefix()+"LAUNCHD=")
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	return cmd, wait, nil
}

func waitForServer(ctx context.Context, dir string, cfg *config.Config, exited <-chan error, launchd bool) (serverRecord, error) {
	logPath := filepath.Join(dir, serverLogFile)
	ready, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for {
		record, err := readServer(dir)
		if err == nil && record.Launchd == launchd && record.request(ready, http.MethodGet, "/healthz") == nil {
			if cfg != nil && record.Config != configDigest(*cfg) {
				return serverRecord{}, fmt.Errorf("server is using earlier settings. Run %s stop, then rerun quickstart", brand.Name)
			}
			return record, nil
		}
		select {
		case <-ready.Done():
			return serverRecord{}, fmt.Errorf("server did not become healthy. Check %s", logPath)
		case <-exited:
			// A foreground serve can win the listener race. Check for its
			// runtime record before reporting a startup failure.
			record, active, err := managedServer(ready, dir)
			if err == nil && active && record.Launchd == launchd &&
				(cfg == nil || record.Config == configDigest(*cfg)) && record.request(ready, http.MethodGet, "/healthz") == nil {
				return record, nil
			}
			return serverRecord{}, fmt.Errorf("server exited during startup. Check %s", logPath)
		case <-time.After(30 * time.Millisecond):
		}
	}
}

func lifecycleCommand(ctx context.Context, name string, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" "+name, flag.ContinueOnError)
	flags.SetOutput(errOut)
	dataDir := flags.String("data-dir", "", "data directory")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%s takes no positional arguments", name)
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	if name == "start" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if errors.Is(err, os.ErrNotExist) {
		_, err = fmt.Fprintln(out, "Server is stopped.")
		return err
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	if name == "status" {
		return reportServer(ctx, dir, agent, out)
	}
	if name == "start" {
		installed, _, err := agentInstallation(agent)
		if err != nil {
			return err
		}
		var record serverRecord
		if installed == dir {
			record, err = startAgent(ctx, agent, dir)
		} else {
			var cfg config.Config
			cfg, err = config.LoadFor(dir)
			if err == nil && cfg.Listen != "127.0.0.1" {
				return errors.New("start requires listen_address = 127.0.0.1")
			}
			if err == nil {
				record, _, err = ensureServer(ctx, cfg)
			}
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Server is running.\nOpen Decide at %s\n%s\n", record.browserOrigin(dir), reviewLinkHelp(dir))
		return err
	}

	installed, _, err := agentInstallation(agent)
	if err != nil {
		return err
	}
	if installed == dir {
		if err := stopAgent(ctx, agent, dir); err != nil {
			return err
		}
	}
	if err := stopDetached(ctx, dir); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Server is stopped.")
	return err
}

func reportServer(ctx context.Context, dir string, agent *service.Agent, out io.Writer) error {
	record, active, err := managedServer(ctx, dir)
	if err != nil {
		return fmt.Errorf("could not identify the local server: %w", err)
	}
	if !active {
		installed, _, err := agentInstallation(agent)
		if err != nil {
			return err
		}
		if installed == dir {
			target, err := agent.Loaded(ctx)
			if err != nil {
				return err
			}
			if target != "" {
				_, err = fmt.Fprintln(out, "LaunchAgent is loaded. The server is not running.")
			} else {
				_, err = fmt.Fprintln(out, "Server is stopped. LaunchAgent is installed.")
			}
			return err
		}
		_, err = fmt.Fprintln(out, "Server is stopped.")
		return err
	}
	if err := record.request(ctx, http.MethodGet, "/healthz"); err != nil {
		return fmt.Errorf("server is active but not healthy: %w", err)
	}
	manager := "local process"
	if record.Launchd {
		manager = "launchd"
	}
	_, err = fmt.Fprintf(out, "Server is running (PID %d, %s).\nOpen Decide at %s\n%s\n", record.PID, manager, record.browserOrigin(dir), reviewLinkHelp(dir))
	return err
}

func stopAgent(ctx context.Context, agent *service.Agent, dir string) error {
	target, err := agent.Loaded(ctx)
	if err != nil || target == "" {
		return err
	}
	if err := agent.Stop(ctx); err != nil {
		return err
	}
	return waitForShutdown(ctx, dir)
}

func stopDetached(ctx context.Context, dir string) error {
	record, active, err := managedServer(ctx, dir)
	if err != nil {
		return fmt.Errorf("could not identify the local server: %w", err)
	}
	if !active {
		return nil
	}
	if record.Launchd {
		return errors.New("the server is managed by launchd. Stop the LaunchAgent before stopping the process")
	}
	if err := record.request(ctx, http.MethodGet, "/healthz"); err != nil {
		return fmt.Errorf("server is active but not healthy: %w", err)
	}
	if err := record.request(ctx, http.MethodPost, controlPath); err != nil {
		return fmt.Errorf("could not stop the local server: %w", err)
	}
	return waitForShutdown(ctx, dir)
}

func waitForShutdown(ctx context.Context, dir string) error {
	wait, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	stopped, err := lockFile(wait, filepath.Join(dir, "serve.lock"), true)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("waiting for server shutdown: %w", err)
	}
	return stopped.Close()
}
