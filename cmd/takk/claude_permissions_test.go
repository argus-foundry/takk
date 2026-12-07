package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/brand"
)

func TestClaudeToolPermission(t *testing.T) {
	for _, test := range []struct {
		name        string
		answer      string
		preexisting bool
	}{
		{name: "accept and remove", answer: "allow"},
		{name: "remember decline", answer: "decline"},
		{name: "keep manually added rule", answer: "allow", preexisting: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			receipts := filepath.Join(home, "."+brand.Name, claudePermissionDir)
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			dir := filepath.Join(home, ".claude")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "settings.json")
			const rule = "mcp__plugin_takk_takk__*"
			allow := []any{"Read", "mcp__another_server__*"}
			if test.preexisting {
				allow = append(allow, rule)
			}
			settings := map[string]any{
				"theme": "dark",
				"permissions": map[string]any{
					"allow": allow, "ask": []any{"Bash(curl:*)"}, "deny": []any{"Edit(./.env)"},
				},
			}
			if err := os.WriteFile(path, mustJSON(settings), 0600); err != nil {
				t.Fatal(err)
			}
			check := func(expected map[string]any) {
				t.Helper()
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var got map[string]any
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, expected) {
					t.Fatalf("settings = %#v, want %#v", got, expected)
				}
			}
			offers := 0
			choose := func() string {
				offers++
				return test.answer
			}
			for range 2 {
				if err := manageClaudePermission(t.Context(), false, choose); err != nil {
					t.Fatal(err)
				}
			}
			wantOffers := 1
			if test.preexisting {
				wantOffers = 0
			}
			if offers != wantOffers {
				t.Fatalf("permission offers = %d, want %d", offers, wantOffers)
			}
			if test.answer == "allow" && !test.preexisting {
				settings["permissions"].(map[string]any)["allow"] = append(allow, rule)
			}
			check(settings)
			receipt := filepath.Join(receipts, permissionReceiptName(dir))
			if test.preexisting == exists(receipt) || exists(filepath.Join(dir, legacyClaudePermissionReceipt)) {
				t.Fatalf("receipt in the product folder: %v, want %v; none in %s", exists(receipt), !test.preexisting, dir)
			}
			if err := manageClaudePermission(t.Context(), true, nil); err != nil {
				t.Fatal(err)
			}
			settings["permissions"].(map[string]any)["allow"] = allow
			check(settings)
			if exists(receipt) || (!test.preexisting && exists(receipt+".lock")) {
				t.Fatal("removal left the receipt or its lock")
			}
		})
	}
}

// A receipt a CLI older than v1.2.2 left in the Claude Code folder moves into
// the data directory, and the old receipt and lock go away.
func TestClaudePermissionAdoptsLegacyReceipt(t *testing.T) {
	for _, state := range []string{"managed", "declined"} {
		t.Run(state, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			receipts := filepath.Join(home, "."+brand.Name, claudePermissionDir)
			dir := filepath.Join(home, "claude")
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			check(os.Mkdir(dir, 0700))
			allow := []any{"Read"}
			if state == "managed" {
				allow = append(allow, claudeBoardRule)
			}
			settingsPath := filepath.Join(dir, "settings.json")
			check(os.WriteFile(settingsPath, mustJSON(map[string]any{"permissions": map[string]any{"allow": allow}}), 0600))
			legacy := filepath.Join(dir, legacyClaudePermissionReceipt)
			check(os.WriteFile(legacy, []byte(state+"\n"), 0600))
			check(os.WriteFile(legacy+".lock", nil, 0600))
			if err := manageClaudePermission(t.Context(), false, func() string {
				t.Fatal("asked again despite the old receipt")
				return ""
			}); err != nil {
				t.Fatal(err)
			}
			receipt := filepath.Join(receipts, permissionReceiptName(dir))
			raw, err := os.ReadFile(receipt)
			if err != nil || !strings.HasPrefix(string(raw), state+"\n") || exists(legacy) || exists(legacy+".lock") {
				t.Fatalf("adopted receipt %q (%v); old receipt left: %v", raw, err, exists(legacy))
			}
			// Uninstall from a CLI that still finds only the old receipt.
			check(os.Remove(receipt))
			check(os.WriteFile(legacy, []byte(state+"\n"), 0600))
			check(manageClaudePermission(t.Context(), true, nil))
			settings, err := readClaudeSettings(dir)
			check(err)
			if slices.Contains(settings.allow, claudeBoardRule) || exists(legacy) || exists(receipt) {
				t.Fatalf("removal through the old receipt: allow %q", settings.allow)
			}
		})
	}
}
