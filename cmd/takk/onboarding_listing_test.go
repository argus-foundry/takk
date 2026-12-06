package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
)

// TestOnboardingListing writes every onboarding card, verbatim as the service
// posts it on a fresh install, for wording review. It does nothing unless
// TAKK_ONBOARDING_LISTING names the file to write:
//
//	TAKK_ONBOARDING_LISTING=promo/out/onboarding.md go test ./cmd/takk -run OnboardingListing
func TestOnboardingListing(t *testing.T) {
	out := os.Getenv(brand.EnvPrefix() + "ONBOARDING_LISTING")
	if out == "" {
		t.Skip("set " + brand.EnvPrefix() + "ONBOARDING_LISTING to write the listing")
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join("..", "..", out)
	}
	ctx := t.Context()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(brand.EnvPrefix()+"CONFIG", "")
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
	agentToken, err := s.CreateToken(ctx, board.Principal{ID: "listing-agent", Role: board.Agent, Project: "listing",
		Session: "listing", Grants: board.GrantRead | board.GrantPost | board.GrantRespond}, time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	env := setupEnvironment{installService: func(config.Config) error { return nil }}
	var probe time.Time
	var doc strings.Builder
	fmt.Fprintf(&doc, "# Takk onboarding: every card, verbatim\n\nSource: this branch (v1.1.0). The cards appear one at a time on the **Getting started** board, in this order. Each one is a decision unless marked otherwise.\n\n"+
		"- **Subject** is the card's title.\n- **Body** is the text under the title.\n- **Options** are the choices: label, then the summary line under it, if there is one.\n"+
		"- **Recommended** and **Why** are the badge and the \"Why the agent recommends it\" box.\n"+
		"- \"Current default\" sentences are added to the body automatically from the current setting. They're shown with the values a fresh install has.\n\n---\n\n")
	n := 0
	card := func(title, note string) board.Item {
		t.Helper()
		items, err := s.List(ctx, reviewer, setup.ID, board.ListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		var open board.Item
		for _, item := range items.Items {
			if !item.Terminal && item.ID > open.ID && item.AuthorPrincipal == "board-setup" && item.Kind != "todo" {
				open = item
			}
		}
		if open.ID == 0 {
			t.Fatalf("no open card for %s", title)
		}
		n++
		fmt.Fprintf(&doc, "## %d. %s%s\n\n- **Subject:** %s\n\n- **Body:** %s\n\n", n, title, note, open.Subject, strings.ReplaceAll(open.Body, "\n", " "))
		if raw, ok := open.Fields["options"]; ok {
			var o board.Options
			if err := json.Unmarshal(raw, &o); err != nil {
				t.Fatal(err)
			}
			doc.WriteString("- **Options:**\n")
			labels := map[string]string{}
			for _, opt := range o.Options {
				labels[opt.ID] = opt.Label
				if opt.Summary != "" {
					fmt.Fprintf(&doc, "  - **%s**: %s\n", opt.Label, opt.Summary)
				} else {
					fmt.Fprintf(&doc, "  - **%s**\n", opt.Label)
				}
			}
			if o.Recommended != "" {
				fmt.Fprintf(&doc, "\n- **Recommended:** %s\n", labels[o.Recommended])
			} else {
				doc.WriteString("\n- **Recommended:** none\n")
			}
			if o.Reason != "" {
				fmt.Fprintf(&doc, "\n- **Why:** %s\n", o.Reason)
			} else {
				doc.WriteString("\n- **Why:** none\n")
			}
		}
		if raw, ok := open.Fields["command"]; ok {
			var command string
			_ = json.Unmarshal(raw, &command)
			fmt.Fprintf(&doc, "- **Command (copyable):** %s\n", command)
		}
		doc.WriteString("\n---\n\n")
		return open
	}
	answer := func(item board.Item, choice string) {
		t.Helper()
		result, err := s.Respond(ctx, reviewer, setup.ID, []board.Response{{ActionID: fmt.Sprintf("listing-%d", item.ID),
			ExpectedRevision: item.Revision, ItemID: item.ID, Action: "answer", Choice: choice}})
		if err != nil || len(result) != 1 || result[0].Outcome != "resolved" {
			t.Fatalf("answer %q: %v (%v)", choice, result, err)
		}
		if err := advanceOnboarding(ctx, s, &cfg, env, "", &probe); err != nil {
			t.Fatal(err)
		}
	}
	answer(card("Start", ""), "yes")
	answer(card("Address", ""), "localhost")
	answer(card("Routing", ""), "project")
	answer(card("Override", " *(skipped when \"Allow agents to choose\" is picked)*"), "allow")
	answer(card("Wake", ""), "wake")
	answer(card("Desktop pane", ""), "browser")
	answer(card("Login service", " *(only when quickstart offers it)*"), "yes")
	theme := card("Try a theme", " *(action, not a decision; closes when the saved theme changes, or you mark it done)*")
	if !strings.HasPrefix(theme.Subject, "Open Settings") {
		t.Fatalf("theme card = %+v", theme)
	}
	preferences := cfg.OnboardingPreferences(false)
	preferences.Theme = "sparse"
	if _, err := s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }); err != nil {
		t.Fatal(err)
	}
	preferences.Theme = "prism"
	if _, err := s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }); err != nil {
		t.Fatal(err)
	}
	card("First post", " *(action, not a decision; appears after the theme card closes)*")
	agentCred := board.Bearer(agentToken.Secret)
	if _, err := s.Post(ctx, agentCred, 0, board.PostInput{Kind: "fyi", Subject: "First real post"}); err != nil {
		t.Fatal(err)
	}
	card("Done", " *(FYI)*")
	doc.WriteString(onboardingListingTail)
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte(doc.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// These cards come from the puma-dev checks, not the preference registry, and
// 1.1 did not change them.
const onboardingListingTail = "## Only if \"Sexy domain\" is picked\n\n" +
	"These todos appear, one for each step that still needs doing. Each has a copyable command.\n\n" +
	"- **Install puma-dev** *(todo)*\n  - **Body:** Run this in Terminal to install puma-dev with Homebrew.\n  - **Command:** `brew install puma-dev`\n\n" +
	"- **Let puma-dev answer for .board** *(todo)*\n  - **Body:** Run this in Terminal to add the local resolver.\n  - **Command:** `sudo puma-dev -setup -d <endings>` *(your existing endings plus board)*\n\n" +
	"- **Restart puma-dev with .board added** *(todo)*\n  - **Body:** Run this in Terminal to serve .board alongside your existing endings.\n  - **Command:** `puma-dev -install -d <endings>`\n\n" +
	"- **Note when a step's check passes:** The local check passed.\n\n- **When all pass** *(FYI)*: Your board now lives at https://takk.board\n\n" +
	"## Only if \"Lazy localhost\" is picked after the domain was set up\n\n- **Closing note on the domain todos:** The board is set to open on localhost.\n\n---\n\n" +
	"## Terminal prompt in `takk quickstart`\n\nThis one appears in the terminal, not on the board:\n\n> Keep the board running after login with launchd? [y/N]\n"
