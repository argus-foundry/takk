package config

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
)

type onboardingSetting struct {
	step, question, recommended, reason string
	body                                string // replaces the setting's description on the card
	options                             []SettingOption
	summaries                           []string
}

func withOnboarding(s setting, card onboardingSetting) setting {
	s.onboarding = card
	return s
}

func (c Config) OnboardingPreferences(offerService bool) board.SetupPreferences {
	return board.SetupPreferences{
		Address: c.Setup.Address, DomainActive: c.UsesDomain(), Mode: c.Board.Mode, Name: c.Board.Name,
		AllowOverride: c.Board.AllowOverride, Kinds: c.Kinds, Wake: c.Setup.Wake, DesktopPane: c.Setup.DesktopPane, Theme: c.Theme,
		LocalURL: c.LocalURL(), DomainURL: "https://" + brand.DomainHost,
		OfferService: offerService, Card: OnboardingCard,
	}
}

func onboardingValues(p board.SetupPreferences) Config {
	return Config{Setup: Setup{Address: p.Address, Wake: p.Wake, DesktopPane: p.DesktopPane},
		Board: Ownership{Mode: p.Mode, Name: p.Name, AllowOverride: p.AllowOverride},
		Kinds: p.Kinds, KeepRunning: p.KeepRunning}
}

func OnboardingChanges(current Config, p board.SetupPreferences) map[string]json.RawMessage {
	values := onboardingValues(p)
	updates := make(map[string]json.RawMessage)
	for _, setting := range registry {
		if setting.virtual || (setting.onboarding.step == "" && setting.Key != "board.name") {
			continue
		}
		value := setting.read(values)
		if !reflect.DeepEqual(value, setting.read(current)) {
			updates[setting.Key], _ = json.Marshal(value)
		}
	}
	return updates
}

func OnboardingCard(step string, p board.SetupPreferences) board.PostInput {
	for _, setting := range registry {
		card := setting.onboarding
		if card.step != step {
			continue
		}
		options := card.options
		if options == nil {
			options = setting.Options
		}
		summaries := card.summaries
		if step == "address" {
			summaries = []string{p.LocalURL, p.DomainURL + " through puma-dev. Requires setting up puma-dev, which takes a few minutes, but makes the board easy to find in your browser."}
		}
		rendered := make([]board.Option, 0, len(options))
		current := currentChoice(setting.read(onboardingValues(p)), options)
		for i, option := range options {
			render := board.Option{ID: option.Value, Label: option.Label}
			if i < len(summaries) {
				render.Summary = summaries[i]
			}
			rendered = append(rendered, render)
		}
		body := setting.Description
		if card.body != "" {
			body = card.body
		}
		if step != "service" && current != "" {
			body += " Current default: **" + current + "**."
		}
		if step == "address" {
			body += " If .board appears in the IANA root zone, the local resolver will take precedence on this Mac."
		}
		raw, _ := json.Marshal(board.Options{Options: rendered, Recommended: card.recommended, Reason: card.reason})
		return board.PostInput{Kind: "decision", Subject: card.question, Body: body, Fields: map[string]json.RawMessage{"options": raw}}
	}
	panic("unknown setup preference: " + step)
}

func currentChoice(value any, options []SettingOption) string {
	switch value := value.(type) {
	case []string:
		return strings.Join(value, ", ")
	case bool:
		if value {
			return options[0].Label
		}
		return options[1].Label
	case board.OwnershipMode:
		return currentChoice(string(value), options)
	case string:
		for _, option := range options {
			if option.Value == value {
				return option.Label
			}
		}
	}
	return ""
}
