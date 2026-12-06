package main

import (
	"testing"

	"github.com/argus-foundry/takk/internal/config"
)

// Settings applies a theme without a restart, so changing it must not make a
// running server look like it has earlier settings.
func TestConfigDigestIgnoresLiveTheme(t *testing.T) {
	cfg := config.Defaults(t.TempDir())
	before := configDigest(cfg)
	cfg.Theme = "sparse"
	if configDigest(cfg) != before {
		t.Fatal("changing the theme changed the server's settings digest")
	}
	cfg.Port++
	if configDigest(cfg) == before {
		t.Fatal("a restart-only setting no longer changes the digest")
	}
}
