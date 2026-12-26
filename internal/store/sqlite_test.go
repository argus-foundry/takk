package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An earlier release knows fewer migrations. It must refuse an upgraded
// database and leave it as it found it.
func TestEarlierReleaseRefusesUpgradedDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.sqlite")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	all := migrations
	migrations = all[:len(all)-1]
	t.Cleanup(func() { migrations = all })
	if db, err := Open(ctx, path); err == nil {
		db.Close()
		t.Fatal("an earlier release opened the upgraded database")
	} else if !strings.Contains(err.Error(), "unsupported schema version") {
		t.Fatalf("open: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the refused database changed: %v", err)
	}
}
