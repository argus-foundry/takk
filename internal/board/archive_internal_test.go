package board

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/store"
)

// Several posts in one transaction to an archived board record one unarchive event.
func TestRepeatedPostsInOneTransactionUnarchiveOnce(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := New(db, Settings{Mode: ProjectMode, Namespace: "test", Name: "default", AllowOverride: true})
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateToken(ctx, Principal{ID: "admin", Role: Administrator}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	admin := Bearer(token.Secret)
	b, err := s.CreateBoard(ctx, admin, "Setup", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveBoard(ctx, admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := authorized(ctx, s, admin, GrantPost, func(tx *sql.Tx, a access) (struct{}, error) {
		archived, err := s.boardFor(ctx, tx, a, b.ID)
		if err != nil || !archived.Archived {
			t.Fatalf("board = %+v, %v", archived, err)
		}
		for _, subject := range []string{"One", "Two", "Three"} {
			if _, err := s.postOnBoard(ctx, tx, a, archived, PostInput{Kind: "todo", Subject: subject}); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	events, err := s.BoardEvents(ctx, admin, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Operation != "unarchived" {
		t.Fatalf("events = %+v", events)
	}
}
