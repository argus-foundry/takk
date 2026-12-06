package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

func TestChooseBoard(t *testing.T) {
	boards := []board.Board{
		{ID: 3, Name: "alpha"}, {ID: 4, Name: "Demo board"}, {ID: 7, Name: "dup"}, {ID: 8, Name: "DUP"}, {ID: 9, Name: "x", Title: "Shown title"},
	}
	for _, tc := range []struct {
		ref  string
		want int64
		err  string
	}{
		{"3", 3, ""},
		{"demo BOARD", 4, ""},
		{"shown title", 9, ""},
		{"99", 0, "no board"},
		{"missing", 0, "no board"},
		{"dup", 0, "2 boards are named"},
	} {
		got, err := chooseBoard(boards, tc.ref)
		if tc.err == "" && (err != nil || got != tc.want) {
			t.Errorf("%q = %d, %v; want %d", tc.ref, got, err, tc.want)
		}
		if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%q error = %v; want %q", tc.ref, err, tc.err)
		}
	}
}

func TestOpenRejectsPositionalArguments(t *testing.T) {
	err := openCommand(context.Background(), []string{"extra"}, &bytes.Buffer{}, &bytes.Buffer{}, func(context.Context, string) bool {
		t.Fatal("opener ran")
		return false
	})
	if err == nil || !strings.Contains(err.Error(), "no positional") {
		t.Fatalf("error = %v", err)
	}
}

func TestOpenPaneRefusesBeforeMintingWhenSettingIsOff(t *testing.T) {
	for name, toml := range map[string]string{"default": "", "explicitly off": "[setup]\ndesktop_pane = false\n"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if toml != "" {
				if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			err := openCommand(context.Background(), []string{"--print", "--pane", "--data-dir", dir}, &out, &bytes.Buffer{}, func(context.Context, string) bool {
				t.Fatal("opener ran")
				return false
			})
			if !errors.Is(err, errPaneOff) || out.Len() != 0 {
				t.Fatalf("err = %v, stdout = %q; want errPaneOff and no output", err, out.String())
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 1 {
				t.Fatalf("refusal wrote into the data directory: %v", entries)
			}
		})
	}
}

func TestLoopbackOriginUsesLocalhostAndTheServersPort(t *testing.T) {
	cfg := config.Config{Port: 9999}
	for _, record := range []serverRecord{{Origin: "http://127.0.0.1:7746"}, {Origin: "http://takk.localhost:7746"}} {
		if got := loopbackOrigin(cfg, record); got != "http://localhost:7746" {
			t.Errorf("loopbackOrigin(%q) = %q, want http://localhost:7746", record.Origin, got)
		}
	}
	cfg.Setup.Address, cfg.Setup.DomainOrigin = "domain", "https://"+brand.DomainHost
	if got := loopbackOrigin(cfg, serverRecord{Origin: "http://127.0.0.1:7337"}); got != "http://localhost:7337" {
		t.Errorf("with the domain active, loopbackOrigin = %q, want the loopback address", got)
	}
	// A server with its own certificate is still reached at the loopback name, never the domain.
	cfg.TLSCertFile = "cert.pem"
	if got := loopbackOrigin(cfg, serverRecord{Origin: "https://127.0.0.1:7337"}); got != "https://localhost:7337" {
		t.Errorf("with TLS, loopbackOrigin = %q, want https://localhost:7337", got)
	}
	if got := loopbackOrigin(cfg, serverRecord{Origin: "https://takk.board"}); got != "https://localhost:9999" {
		t.Errorf("a record with no port falls back to the configured port, got %q", got)
	}
}
