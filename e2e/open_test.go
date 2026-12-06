//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

// TestOpenPrintStartsServerAndMintsOneUseLink runs the built CLI with a
// temporary data directory and port. It never opens a browser (--print).
func TestOpenPrintStartsServerAndMintsOneUseLink(t *testing.T) {
	root := t.TempDir()
	source, err := filepath.Abs("..")
	check(t, err)
	binary := filepath.Join(root, brand.Name)
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/"+brand.Name)
	build.Dir = source
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	home, data, project := filepath.Join(root, "home"), filepath.Join(root, "data"), filepath.Join(root, "my-project")
	check(t, os.Mkdir(home, 0700))
	check(t, os.Mkdir(project, 0700))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	check(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	check(t, listener.Close())
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_CONFIG_HOME=" + home,
		brand.EnvPrefix() + "PORT=" + fmt.Sprint(port)}
	dataFlag := "--data-dir=" + data
	run := func(arguments ...string) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, arguments...)
		cmd.Dir, cmd.Env = project, env
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if err != nil {
			err = fmt.Errorf("%w: %s", err, stderr.String())
		}
		return strings.TrimSpace(stdout.String()), err
	}
	// `open` starts a detached server (own session), so nothing else reaps it.
	// Cleanups run after t.Context() is cancelled, so stop it with a context
	// of its own, then kill by recorded PID if the graceful stop failed.
	t.Cleanup(func() { stopDetachedServer(t, binary, project, env, data, dataFlag) })

	if status, _ := run("status", dataFlag); !strings.Contains(status, "stopped") {
		t.Fatalf("server should start stopped: %q", status)
	}
	// The desktop pane is off by default: --pane mints no link, prints
	// nothing and does not even start the server.
	if out, err := run("open", "--print", "--pane", dataFlag); err == nil || out != "" {
		t.Fatalf("--pane with the setting off = %q, %v; want failure and no output", out, err)
	}
	if status, _ := run("status", dataFlag); !strings.Contains(status, "stopped") {
		t.Fatalf("a refused --pane started the server: %q", status)
	}
	link, err := run("open", "--print", dataFlag)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(link, "\n") != 0 {
		t.Fatalf("--print should print only the link: %q", link)
	}
	if status, _ := run("status", dataFlag); !strings.Contains(status, "running") {
		t.Fatalf("open did not start the server: %q", status)
	}
	parsed, err := url.Parse(link)
	check(t, err)
	fragment, err := url.ParseQuery(parsed.Fragment)
	check(t, err)
	if parsed.Path != "/decide" || parsed.Host != net.JoinHostPort(brand.LocalHost(), fmt.Sprint(port)) ||
		len(fragment.Get("ticket")) != 43 || parsed.Query().Get("board") == "" {
		t.Fatalf("invalid link %q", link)
	}
	exchange := func(ticket string) int {
		jar, err := cookiejar.New(nil)
		check(t, err)
		client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
		body := strings.NewReader(fmt.Sprintf(`{"ticket":%q}`, ticket))
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/v1/human-sessions", port), body)
		check(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", fmt.Sprintf("http://127.0.0.1:%d", port))
		res, err := client.Do(req)
		check(t, err)
		res.Body.Close()
		return res.StatusCode
	}
	if got := exchange(fragment.Get("ticket")); got != http.StatusCreated {
		t.Fatalf("first use of the link = %d", got)
	}
	if got := exchange(fragment.Get("ticket")); got == http.StatusCreated {
		t.Fatal("the link worked twice")
	}

	again, err := run("open", "--print", dataFlag)
	if err != nil || again == link {
		t.Fatalf("second open should mint a fresh link: %q %v", again, err)
	}
	if _, err := run("open", "--print", "--board", "no-such-board", dataFlag); err == nil {
		t.Fatal("unknown board accepted")
	}
	// Turning the setting on in the data directory's config lets --print --pane
	// mint a link, and --pane without --print still never opens a browser.
	check(t, config.SaveSettings(filepath.Join(data, "config.toml"), map[string]any{"setup.desktop_pane": true}))
	paneLink, err := run("open", "--print", "--pane", dataFlag)
	if err != nil || !strings.HasPrefix(paneLink, "http") || paneLink == link || strings.Count(paneLink, "\n") != 0 {
		t.Fatalf("--pane with the setting on = %q, %v", paneLink, err)
	}
	// The pane link uses the loopback address (the pane blocks the domain's
	// subresources), on the server's real port, and signs in there.
	paneURL, err := url.Parse(paneLink)
	check(t, err)
	paneTicket, err := url.ParseQuery(paneURL.Fragment)
	check(t, err)
	if paneURL.Scheme != "http" || paneURL.Host != net.JoinHostPort("localhost", fmt.Sprint(port)) || paneURL.Path != "/decide" || len(paneTicket.Get("ticket")) != 43 {
		t.Fatalf("pane link = %q, want http://localhost:%d/decide with a ticket", paneLink, port)
	}
	paneJar, err := cookiejar.New(nil)
	check(t, err)
	paneClient := &http.Client{Jar: paneJar, Timeout: 5 * time.Second}
	paneOrigin := fmt.Sprintf("http://localhost:%d", port)
	paneReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, paneOrigin+"/api/v1/human-sessions", strings.NewReader(fmt.Sprintf(`{"ticket":%q}`, paneTicket.Get("ticket"))))
	check(t, err)
	paneReq.Header.Set("Content-Type", "application/json")
	paneReq.Header.Set("Origin", paneOrigin)
	paneRes, err := paneClient.Do(paneReq)
	check(t, err)
	paneRes.Body.Close()
	if paneRes.StatusCode != http.StatusCreated {
		t.Fatalf("pane ticket exchange at the loopback origin = %d", paneRes.StatusCode)
	}
	sessionReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, paneOrigin+"/api/v1/human-sessions/current", nil)
	check(t, err)
	sessionRes, err := paneClient.Do(sessionReq)
	check(t, err)
	sessionRes.Body.Close()
	if sessionRes.StatusCode != http.StatusOK {
		t.Fatalf("session cookie not accepted at the loopback origin = %d", sessionRes.StatusCode)
	}
	if out, err := run("open", "--pane", dataFlag); err == nil || out != "" {
		t.Fatalf("--pane without --print = %q, %v; want failure and no output", out, err)
	}
	byID, err := run("open", "--print", "--board", parsed.Query().Get("board"), dataFlag)
	if err != nil || !strings.Contains(byID, "board="+parsed.Query().Get("board")) {
		t.Fatalf("--board by id: %q %v", byID, err)
	}
}

// stopDetachedServer stops the server that `open` left running in dataDir. It
// asks the CLI to stop it, and if the process is still alive afterwards it
// kills it by the PID in the data directory's server.pid and waits for it to go.
func stopDetachedServer(t *testing.T, binary, project string, env []string, dataDir, dataFlag string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stop := exec.CommandContext(ctx, binary, "stop", dataFlag)
	stop.Dir, stop.Env = project, env
	if output, err := stop.CombinedOutput(); err != nil {
		t.Logf("stop: %v: %s", err, output)
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "server.pid"))
	if err != nil {
		return // no record: the server never started or removed it on exit
	}
	var record struct{ PID int }
	if json.Unmarshal(raw, &record) != nil || record.PID <= 1 {
		return
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if syscall.Kill(record.PID, 0) != nil {
			return
		}
	}
	t.Errorf("server %d still running after stop; killing it", record.PID)
	_ = syscall.Kill(record.PID, syscall.SIGKILL)
}
