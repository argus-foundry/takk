package api

import (
	"regexp"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

func TestThemeTokenCompleteness(t *testing.T) {
	data := theme.Stylesheet()
	blocks := regexp.MustCompile(`([^{}]+)\{([^{}]+)\}`).FindAllStringSubmatch(data, -1)
	declarations := regexp.MustCompile(`(--[\w-]+)\s*:\s*([^;]+);`)
	palette := regexp.MustCompile(`\[data-preview="([a-z]+)"\]`)
	byTheme := map[string]map[string]bool{}
	all := map[string]bool{}
	for _, block := range blocks {
		tokens := declarations.FindAllStringSubmatch(block[2], -1)
		name := palette.FindStringSubmatch(block[1])
		if name == nil {
			continue
		}
		if _, exists := byTheme[name[1]]; exists {
			t.Fatalf("duplicate palette %s", name[1])
		}
		byTheme[name[1]] = map[string]bool{}
		for _, token := range tokens {
			if strings.TrimSpace(token[2]) == "" || byTheme[name[1]][token[1]] {
				t.Fatalf("%s has an empty or duplicate definition of %s", name[1], token[1])
			}
			byTheme[name[1]][token[1]], all[token[1]] = true, true
		}
	}
	if len(byTheme) != 8 {
		t.Fatalf("found %d visual palettes, want eight", len(byTheme))
	}
	tokenDocs := theme.Tokens()
	if len(tokenDocs) != len(all) {
		t.Errorf("schema documents %d tokens, CSS declares %d", len(tokenDocs), len(all))
	}
	for _, token := range tokenDocs {
		if !all["--"+token.Key] || token.Kind == "" || token.Affects == "" || token.Constraints == "" {
			t.Errorf("invalid token reference: %+v", token)
		}
	}
	cfg := config.Defaults(t.TempDir())
	for _, field := range config.SettingFields(cfg, cfg) {
		if field.Key != "theme" {
			continue
		}
		for _, option := range field.Options {
			if option.Value == "system" {
				continue
			}
			for token := range all {
				if !byTheme[option.Value][token] {
					t.Errorf("%s is missing %s", option.Value, token)
				}
			}
		}
	}
	for _, token := range []string{"--bg", "--ink", "--display", "--body", "--card-size", "--card-space", "--r-lg", "--card-border", "--shadow", "--card-blur"} {
		if !all[token] {
			t.Errorf("no palette defines %s", token)
		}
	}

	// The rail dimensions, its measured counters, and the spinning border's
	// angle, and the safe-area-padded header height are layout state, not appearance tokens.
	layout := map[string]bool{
		"--rail-width": true, "--annotation-width": true, "--rail-count-kinds": true,
		"--rail-count-digits": true, "--spin": true, "--safe-top": true, "--bar-total": true,
	}
	reference := regexp.MustCompile(`var\((--[\w-]+)`)
	for _, file := range []string{"palettes.css", "style.css", "settings.css", "local-paths.css"} {
		css := data
		if file != "palettes.css" {
			raw, err := decideAssets.ReadFile("static/" + file)
			if err != nil {
				t.Fatal(err)
			}
			css = string(raw)
		}
		for _, match := range reference.FindAllStringSubmatch(css, -1) {
			if token := match[1]; !all[token] && !layout[token] {
				t.Errorf("%s references undefined token %s", file, token)
			}
		}
	}
}
