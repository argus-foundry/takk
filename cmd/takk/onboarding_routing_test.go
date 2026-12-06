package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
)

// "Allow agents to choose" saves Per repo with board overrides on and skips the
// override card; Per session still asks the override question.
func TestOnboardingRoutingChoices(t *testing.T) {
	for _, tc := range []struct {
		choice       string
		mode         board.OwnershipMode
		override     bool
		asksOverride bool
	}{
		{"choose", board.ProjectMode, true, false},
		{"session", board.SessionMode, true, true},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			ctx := t.Context()
			t.Setenv("HOME", t.TempDir())
			t.Setenv("TAKK_CONFIG", "")
			cfg := config.Defaults(t.TempDir())
			cfg.Board.Mode, cfg.Board.AllowOverride = board.NamedMode, false
			cfg.Board.Name = "fixed"
			if _, err := ensureLocalConfig(cfg); err != nil {
				t.Fatal(err)
			}
			s, closeDB, err := openBoardService(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer closeDB()
			token, err := s.CreateToken(ctx, localReviewer, time.Time{}, 0)
			if err != nil {
				t.Fatal(err)
			}
			reviewer := board.Bearer(token.Secret)
			setup, err := s.PrepareOnboarding(ctx, reviewer)
			if err != nil {
				t.Fatal(err)
			}
			open := func(prefix string) (board.Item, bool) {
				items, err := s.List(ctx, reviewer, setup.ID, board.ListFilter{})
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range items.Items {
					if !item.Terminal && strings.HasPrefix(item.Subject, prefix) {
						return item, true
					}
				}
				return board.Item{}, false
			}
			var probe time.Time
			answer := func(subject, choice string) {
				t.Helper()
				card, ok := open(subject)
				if !ok {
					t.Fatalf("open card %q missing", subject)
				}
				result, err := s.Respond(ctx, reviewer, setup.ID, []board.Response{{
					ActionID: fmt.Sprintf("answer-%d", card.ID), ExpectedRevision: card.Revision,
					ItemID: card.ID, Action: "answer", Choice: choice,
				}})
				if err != nil || len(result) != 1 || result[0].Outcome != "resolved" {
					t.Fatalf("answer %q: %v (%v)", subject, result, err)
				}
				if err := advanceOnboarding(ctx, s, &cfg, setupEnvironment{}, "", &probe); err != nil {
					t.Fatal(err)
				}
			}
			answer("Set up your preferences", "yes")
			answer("Where should your board", "localhost")
			answer("Which board should agents", tc.choice)
			if _, asked := open("Can agents switch boards"); asked != tc.asksOverride {
				t.Fatalf("override card open = %v, want %v", asked, tc.asksOverride)
			}
			if tc.asksOverride {
				answer("Can agents switch boards", "allow")
			}
			if _, ok := open("Should an answer wake Claude"); !ok {
				t.Fatal("the wake card did not follow")
			}
			if cfg.Board.Mode != tc.mode || cfg.Board.AllowOverride != tc.override {
				t.Fatalf("saved mode %q, override %v", cfg.Board.Mode, cfg.Board.AllowOverride)
			}
		})
	}
}
