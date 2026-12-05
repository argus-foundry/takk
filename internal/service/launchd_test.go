package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
)

func TestLaunchAgentPlist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binary := filepath.Join(home, "checkout & <source>", "bin", brand.Name)
	data := filepath.Join(home, "data & notes")
	settings := filepath.Join(home, "user's config.toml")
	env := map[string]string{brand.EnvPrefix() + "CONFIG": settings}
	agent := NewAgent(home, 501, func(context.Context, ...string) ([]byte, error) {
		t.Fatal("writing a plist must not call launchctl")
		return nil, nil
	})
	if err := agent.Write(binary, data, env); err != nil {
		t.Fatal(err)
	}
	if gotDir, gotBinary, err := agent.Installation(); err != nil || gotDir != data || gotBinary != binary {
		t.Fatalf("installed data directory = %q, binary = %q, error = %v", gotDir, gotBinary, err)
	}
	path := filepath.Join(home, "Library", "LaunchAgents", "io.argus-foundry."+brand.Name+".plist")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, snippet := range []string{
		"<key>RunAtLoad</key>\n    <true", "<key>KeepAlive</key>\n    <true",
		"<string>serve</string>", "checkout &amp; &lt;source&gt;", "user&#39;s config.toml",
		"data &amp; notes/server.log",
	} {
		if !strings.Contains(string(raw), snippet) {
			t.Errorf("plist missing %q:\n%s", snippet, raw)
		}
	}
	if err := agent.Write(binary, filepath.Join(home, "other"), nil); err == nil {
		t.Fatal("overwrote an existing agent")
	}
	if err := agent.Remove(); err != nil {
		t.Fatal(err)
	}
	if err := agent.Remove(); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchctlLifecycle(t *testing.T) {
	for _, domain := range []string{"gui/501", "user/501"} {
		t.Run(domain, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			var calls [][]string
			var loaded string
			agent := NewAgent(home, 501, func(_ context.Context, args ...string) ([]byte, error) {
				calls = append(calls, args)
				switch args[0] {
				case "print":
					if args[1] != loaded {
						return []byte("Could not find service"), errors.New("exit status 113")
					}
				case "bootstrap":
					if args[1] != domain {
						return []byte("Could not find domain"), errors.New("exit status 125")
					}
					loaded = domain + "/" + Label()
				case "bootout":
					loaded = ""
				}
				return nil, nil
			})
			ctx := t.Context()
			if err := agent.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if err := agent.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if err := agent.Stop(ctx); err != nil {
				t.Fatal(err)
			}
			if err := agent.Stop(ctx); err != nil {
				t.Fatal(err)
			}
			var actions [][]string
			for _, call := range calls {
				if call[0] != "print" {
					actions = append(actions, call)
				}
			}
			want := [][]string{{"bootstrap", "gui/501", agent.Path}}
			if domain == "user/501" {
				want = append(want, []string{"bootstrap", domain, agent.Path})
			}
			target := domain + "/" + Label()
			want = append(want, []string{"kickstart", target}, []string{"bootout", target})
			if !reflect.DeepEqual(actions, want) {
				t.Fatalf("launchctl actions = %v, want %v", actions, want)
			}
		})
	}
}

func TestLaunchctlLookupFailureIsNotAnUnloadedJob(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	agent := NewAgent(home, 501, func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] != "print" {
			t.Fatalf("unexpected launchctl action %v", args)
		}
		return []byte("Operation not permitted"), errors.New("exit status 1")
	})
	if err := agent.Start(t.Context()); err == nil {
		t.Fatal("ignored the launchctl lookup error")
	}
}

func TestPlistBooleansAreSelfClosing(t *testing.T) {
	home := t.TempDir()
	agent := NewAgent(home, 501, nil)
	if err := agent.Write(filepath.Join(home, "bin", brand.Name), filepath.Join(home, "data"), nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(agent.Path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, bad := range []string{"<true></true>", "<false></false>"} {
		if strings.Contains(text, bad) {
			t.Errorf("launchd rejects %s:\n%s", bad, text)
		}
	}
	if strings.Count(text, "<true/>") != 2 {
		t.Errorf("want RunAtLoad and KeepAlive as <true/>:\n%s", text)
	}
	if plutil, err := exec.LookPath("plutil"); err == nil {
		if out, err := exec.Command(plutil, "-lint", agent.Path).CombinedOutput(); err != nil {
			t.Fatalf("plutil -lint: %v: %s", err, out)
		}
	}
}

func TestInstallationReadsBothBooleanForms(t *testing.T) {
	home := t.TempDir()
	agent := NewAgent(home, 501, nil)
	binary, data := filepath.Join(home, "bin", brand.Name), filepath.Join(home, "data")
	if err := agent.Write(binary, data, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(agent.Path)
	if err != nil {
		t.Fatal(err)
	}
	expanded := strings.ReplaceAll(string(raw), "<true/>", "<true></true>")
	if err := os.WriteFile(agent.Path, []byte(expanded), 0600); err != nil {
		t.Fatal(err)
	}
	if d, b, err := agent.Installation(); err != nil || d != data || b != binary {
		t.Fatalf("expanded form: %q %q %v", d, b, err)
	}
}

func TestBootstrapFailureExplainsHowToDiagnose(t *testing.T) {
	err := commandError(errors.New("exit status 5"), []byte("Bootstrap failed: 5: Input/output error"), "bootstrap", "gui/501", "/x.plist")
	for _, want := range []string{"Input/output error", "log show", Label(), "Allow in the Background"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if other := commandError(errors.New("x"), nil, "kickstart", "t"); strings.Contains(other.Error(), "log show") {
		t.Errorf("hint leaked into %v", other)
	}
}

// TestLaunchdAcceptsPlist bootstraps the generated plist into the real launchd
// under a throwaway label. Run it with TAKK_LAUNCHD_TEST=1 on macOS.
func TestLaunchdAcceptsPlist(t *testing.T) {
	if os.Getenv("TAKK_LAUNCHD_TEST") != "1" || runtime.GOOS != "darwin" {
		t.Skip("set TAKK_LAUNCHD_TEST=1 on macOS to bootstrap a throwaway job")
	}
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	label := "local.takk-test." + hex.EncodeToString(buf)
	dir := t.TempDir()
	path := filepath.Join(dir, label+".plist")
	home := t.TempDir()
	agent := NewAgent(home, os.Getuid(), nil)
	if err := agent.Write("/usr/bin/true", dir, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(agent.Path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "<string>"+Label()+"</string>", "<string>"+label+"</string>")
	text = strings.Replace(text, "<key>RunAtLoad</key>\n    <true/>", "<key>RunAtLoad</key>\n    <false/>", 1)
	text = strings.Replace(text, "<key>KeepAlive</key>\n    <true/>", "<key>KeepAlive</key>\n    <false/>\n    <key>AbandonProcessGroup</key>\n    <true/>", 1)
	if !strings.Contains(text, label) || !strings.Contains(text, "<false/>") {
		t.Fatalf("failed to build the throwaway plist:\n%s", text)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	domain := "gui/" + strconv.Itoa(os.Getuid())
	t.Cleanup(func() { _, _ = RunLaunchctl(context.Background(), "bootout", domain+"/"+label) })
	if out, err := RunLaunchctl(t.Context(), "bootstrap", domain, path); err != nil {
		t.Fatalf("launchctl bootstrap %s: %v: %s", path, err, out)
	}
}
