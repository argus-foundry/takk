package theme

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomThemeLifecycle(t *testing.T) {
	dir := t.TempDir()
	store := Store{DataDir: dir}
	source := "name = 'Lake cabin'\nextends = 'sparse'\n[tokens]\nbg = '#DEF'\ncard-space = '1rem 24px'\nbody = 'serif'\nshadow = 'preset:brassworks'\n"
	custom, err := store.Install("lake-cabin", source, false)
	if err != nil || custom.ID != "custom-lake-cabin" || custom.Extends != "sparse" {
		t.Fatalf("install: %+v, %v", custom, err)
	}
	if _, err := store.Install("lake-cabin", source, false); !errors.Is(err, ErrThemeExists) {
		t.Fatalf("overwrite without replace: %v", err)
	}
	if _, err := store.Install("lake-cabin", source, true); err != nil {
		t.Fatal(err)
	}
	reopened := Store{DataDir: dir}
	theme := reopened.Get(custom.ID)
	if theme.Name != "Lake cabin" || theme.Extends != "sparse" || len(theme.Tokens) != 4 || theme.Error != "" {
		t.Fatalf("read: %+v", theme)
	}
	css := reopened.CSS()
	if !strings.Contains(css, `[data-custom-theme="`+custom.ID+`"]`) ||
		!strings.Contains(css, "--bg: #ddeeff;") || strings.Contains(css, "--ink:") {
		t.Fatalf("unexpected custom stylesheet: %s", css)
	}
	if err := reopened.Delete(custom.ID); err != nil || reopened.Get(custom.ID).ID != "" {
		t.Fatalf("delete: %v", err)
	}
}

func TestInvalidCustomThemeFallsBackAndPreservesOverrides(t *testing.T) {
	store := Store{DataDir: t.TempDir()}
	const header = "name = 'First edition'\nextends = 'bookish'\n[tokens]\n"
	custom, err := store.Install("first-edition", header, false)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"bg":              `#fff; } @import "https://example.test/css"`,
		"accent":          `url(https://example.test/)`,
		"button-bg":       `expression(alert(1))`,
		"body":            `Anything, url(http://example.test/)`,
		"card-space":      "10px; position: fixed",
		"unknown-key":     "#aabbcc",
		"waiting-opacity": "2",
	} {
		input := header + fmt.Sprintf("%s = %q\n", key, value)
		if _, err := store.Install("first-edition", input, true); err == nil {
			t.Errorf("accepted %s=%q", key, value)
		}
	}
	if theme := store.Get(custom.ID); len(theme.Tokens) != 0 || theme.Error != "" {
		t.Fatalf("invalid updates modified the file: %+v", theme)
	}
	file := filepath.Join(store.DataDir, "themes", strings.TrimPrefix(custom.ID, "custom-")+".toml")
	if err := os.WriteFile(file, []byte("name = 'Broken'\nextends = 'bookish'\n[tokens]\nbg = 'url(https://example.test/)'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if theme := store.Get(custom.ID); theme.Extends != "bookish" || theme.Error == "" || store.CSS() != "" {
		t.Fatalf("invalid on-disk theme: %+v", theme)
	}
	if err := os.WriteFile(file, []byte("name = 'Broken'\nextends = 'bookish'\n[tokens\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if theme := store.Get(custom.ID); theme.Extends != "bookish" || theme.Error == "" {
		t.Fatalf("invalid TOML lost its readable base: %+v", theme)
	}
}

func TestBuiltinStyleContrast(t *testing.T) {
	for _, builtin := range Builtins() {
		t.Run(builtin.ID, func(t *testing.T) {
			minimum := 4.5
			if builtin.ID == "ink" {
				minimum = 7
			}
			if issues := contrast(builtin.ID, nil, minimum); len(issues) != 0 {
				t.Errorf("contrast warnings: %+v", issues)
			}
		})
	}
}

// TestCustomStyleKindsContrast runs the same text and control checks over the
// quiet-harbor custom style used by the browser tests, which keeps muted text
// close to body ink and is the style most likely to blur the Kinds section.
func TestCustomStyleKindsContrast(t *testing.T) {
	overrides := map[string]string{
		"bg": "#e6ede3", "surface": "#fbf6e9", "ink": "#20372b", "ink-2": "#2f4c3d", "muted": "#435948",
		"faint": "#445748", "accent": "#285e48", "accent-ink": "#285e48", "accent-soft": "#deebe0",
		"rail-bg": "#dbe7d8", "chrome": "#e0eade", "rail-current-bg": "#caded0",
	}
	if issues := contrast("bookish", overrides, 4.5); len(issues) != 0 {
		t.Errorf("contrast warnings: %+v", issues)
	}
}
