package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func cardOptions(t *testing.T, step string) (board.PostInput, board.Options) {
	t.Helper()
	card := OnboardingCard(step, Defaults("").OnboardingPreferences(false))
	var options board.Options
	if err := json.Unmarshal(card.Fields["options"], &options); err != nil {
		t.Fatal(err)
	}
	return card, options
}

func TestOnboardingCardWording(t *testing.T) {
	summaries := func(o board.Options) map[string]string {
		out := make(map[string]string)
		for _, opt := range o.Options {
			out[opt.ID+"|"+opt.Label] = opt.Summary
		}
		return out
	}
	t.Run("address", func(t *testing.T) {
		_, o := cardOptions(t, "address")
		got := summaries(o)["domain|Sexy domain"]
		for _, want := range []string{"https://takk.board", "puma-dev", "takes a few minutes", "easy to find in your browser"} {
			if !strings.Contains(got, want) {
				t.Errorf("domain summary %q lacks %q", got, want)
			}
		}
	})
	t.Run("routing", func(t *testing.T) {
		card, o := cardOptions(t, "routing")
		got := summaries(o)
		if got["project|Per repo"] != "All agents you start in the same repo (folder) post to the same board." || o.Recommended != "project" {
			t.Errorf("per repo = %q, recommended %q", got["project|Per repo"], o.Recommended)
		}
		if !strings.Contains(got["session|Per session"], "CLAUDE.md rules so only the coordinator posts") {
			t.Errorf("per session = %q", got["session|Per session"])
		}
		choose := got["choose|Allow agents to choose"]
		if !strings.HasPrefix(choose, "Agents choose the board they use. You can give your agents instructions on how to pick.") || !strings.Contains(choose, "repo's board") {
			t.Errorf("choose = %q", choose)
		}
		if len(o.Options) != 3 || strings.Contains(card.Body, "Named") {
			t.Errorf("routing options = %+v, body %q", o.Options, card.Body)
		}
	})
	t.Run("override", func(t *testing.T) {
		_, o := cardOptions(t, "override")
		if got := summaries(o)["allow|Let agents switch boards"]; got != "This includes telling them which board to use and letting them select it." {
			t.Errorf("override summary = %q", got)
		}
	})
	t.Run("wake", func(t *testing.T) {
		_, o := cardOptions(t, "wake")
		got := summaries(o)["wait|Wait until I message it"]
		if !strings.Contains(got, "interact with the agent again") || !strings.Contains(got, "idle until you send it a message") {
			t.Errorf("wait summary = %q", got)
		}
	})
	t.Run("pane", func(t *testing.T) {
		card, o := cardOptions(t, "pane")
		got := summaries(o)
		if strings.Contains(card.Body, "operate the board as you") {
			t.Errorf("pane body keeps the warning: %q", card.Body)
		}
		if got["pane|Open in the app's browser pane"] != "Choose this if you want to see the decision board inside Claude desktop itself." ||
			got["browser|Open in my own browser"] != "This is the default." || o.Reason != "" || o.Recommended != "" {
			t.Errorf("pane options = %+v", o)
		}
	})
	t.Run("kinds card is gone", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("kinds is still an onboarding step")
			}
		}()
		cardOptions(t, "kinds")
	})
}

func TestSettingsKeepsFullDesktopPaneDescription(t *testing.T) {
	for _, f := range SettingFields(Defaults(""), Defaults("")) {
		if f.Key == "setup.desktop_pane" && !strings.Contains(f.Description, "operate the board as you") {
			t.Errorf("Settings description = %q", f.Description)
		}
	}
}
