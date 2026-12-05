package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
)

func TestOnboardingServiceDecision(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offer  bool
		choice string
	}{
		{"accept", true, "yes"},
		{"decline", true, "no"},
		{"unavailable", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			t.Setenv("HOME", t.TempDir())
			t.Setenv("TAKK_CONFIG", "")
			cfg := config.Defaults(t.TempDir())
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
			checkCard := func(subject string) board.Item {
				t.Helper()
				items, err := s.List(ctx, reviewer, setup.ID, board.ListFilter{})
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range items.Items {
					if !item.Terminal && strings.HasPrefix(item.Subject, subject) {
						return item
					}
				}
				t.Fatalf("open card %q missing", subject)
				return board.Item{}
			}
			env := setupEnvironment{}
			installed := 0
			if tc.offer {
				env.installService = func(selected config.Config) error {
					checkCard("Open Claude")
					if selected.DataDir != cfg.DataDir {
						t.Fatalf("installation data directory = %q", selected.DataDir)
					}
					installed++
					return nil
				}
			}
			var probe time.Time
			answer := func(subject, choice string) {
				t.Helper()
				card := checkCard(subject)
				result, err := s.Respond(ctx, reviewer, setup.ID, []board.Response{{
					ActionID: fmt.Sprintf("answer-%d", card.ID), ExpectedRevision: card.Revision,
					ItemID: card.ID, Action: "answer", Choice: choice,
				}})
				if err != nil || len(result) != 1 || result[0].Outcome != "resolved" {
					t.Fatalf("answer %q: %v (%v)", subject, result, err)
				}
				if err := advanceOnboarding(ctx, s, &cfg, env, "", &probe); err != nil {
					t.Fatal(err)
				}
			}
			answer("Set up your preferences", "yes")
			answer("Where should your board", "localhost")
			answer("Which board should agents", "project")
			answer("Can agents switch boards", "allow")
			answer("Which item kinds", "keep")
			answer("Should an answer wake Claude", "wait")
			answer("Open the board inside the Claude desktop app", "browser")
			if tc.offer {
				answer("Keep the board running", tc.choice)
			}
			checkCard("Open Claude")
			want := 0
			if tc.choice == "yes" {
				want = 1
			}
			if installed != want {
				t.Fatalf("installations = %d, want %d", installed, want)
			}
		})
	}
}
