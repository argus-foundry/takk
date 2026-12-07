package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

func productHome(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	home, err := config.HomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestIsPluginCLI(t *testing.T) {
	home := productHome(t)
	cli := filepath.Join(home, "bin", brand.Name)
	other := filepath.Join(t.TempDir(), "bin", brand.Name)
	for _, path := range []string{cli, other} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if !isPluginCLI(cli) || isPluginCLI(other) {
		t.Fatalf("plugin CLI detection: %v %v", isPluginCLI(cli), isPluginCLI(other))
	}
}

func TestRemovePluginCLIClearsReadOnlyModuleCache(t *testing.T) {
	home := productHome(t)
	cache := filepath.Join(home, "go", "pkg", "mod", "example.com", "m@v1.0.0")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "go.mod"), []byte("module m\n"), 0400); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{cache, filepath.Dir(cache)} {
		if err := os.Chmod(dir, 0500); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(cache), 0700); _ = os.Chmod(cache, 0700) })
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", brand.Name), nil, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for range 2 {
		if err := removePluginCLI(&out); err != nil {
			t.Fatal(err)
		}
	}
	if exists(filepath.Join(home, "bin")) || exists(filepath.Join(home, "go")) || strings.Count(out.String(), "Removed") != 2 {
		t.Fatalf("plugin CLI left behind: %q", out.String())
	}
}

func TestRemoveLocalDataTakesLocksAndJournal(t *testing.T) {
	dir := t.TempDir()
	names := []string{"board.sqlite-journal", "quickstart.lock", "serve.lock"}
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeLocalData(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if exists(filepath.Join(dir, name)) {
			t.Errorf("left %s", name)
		}
	}
}

func TestRemoveEmptyProductHome(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		home := productHome(t)
		data := filepath.Join(home, "data")
		if err := os.MkdirAll(data, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{moveLockFile, moveFailedFile} {
			if err := os.WriteFile(filepath.Join(home, name), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		return home, data
	}
	t.Run("empty", func(t *testing.T) {
		home, data := setup(t)
		var out bytes.Buffer
		if err := removeEmptyProductHome(t.Context(), data, &out); err != nil {
			t.Fatal(err)
		}
		if exists(home) || !strings.Contains(out.String(), home) {
			t.Fatalf("product folder kept: %q", out.String())
		}
	})
	t.Run("receipts for a rule elsewhere stay", func(t *testing.T) {
		home, data := setup(t)
		receipts := filepath.Join(home, claudePermissionDir)
		if err := os.MkdirAll(receipts, 0700); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"a": "declined\n/x\n", "a.lock": "", "b": "managed\n/y\n", "b.lock": "", "c.lock": ""} {
			if err := os.WriteFile(filepath.Join(receipts, name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := removeEmptyProductHome(t.Context(), data, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		left, _ := os.ReadDir(receipts)
		if len(left) != 2 || left[0].Name() != "b" || left[1].Name() != "b.lock" || !exists(home) {
			t.Fatalf("receipts left: %v", left)
		}
	})
	t.Run("custom themes stay", func(t *testing.T) {
		home, data := setup(t)
		if err := os.MkdirAll(filepath.Join(data, "themes"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := removeEmptyProductHome(t.Context(), data, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(data, "themes")) || !exists(home) {
			t.Fatal("removed a folder that still held themes")
		}
	})
	t.Run("unfinished move stays", func(t *testing.T) {
		home, data := setup(t)
		if err := os.Mkdir(filepath.Join(home, stagingDirName), 0700); err != nil {
			t.Fatal(err)
		}
		if err := removeEmptyProductHome(t.Context(), data, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(home, stagingDirName)) || !exists(filepath.Join(home, moveLockFile)) {
			t.Fatal("removed the state of an unfinished move")
		}
	})
	t.Run("running move stays", func(t *testing.T) {
		home, data := setup(t)
		held, err := lockFile(t.Context(), filepath.Join(home, moveLockFile), false)
		if err != nil || held == nil {
			t.Fatal(err)
		}
		defer held.Close()
		if err := removeEmptyProductHome(t.Context(), data, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(home, moveLockFile)) {
			t.Fatal("removed the lock of a running move")
		}
	})
	t.Run("custom data directory", func(t *testing.T) {
		home, _ := setup(t)
		custom := t.TempDir()
		if err := removeEmptyProductHome(t.Context(), custom, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !exists(home) || !exists(custom) {
			t.Fatal("removed folders for a data directory outside the product folder")
		}
	})
}
