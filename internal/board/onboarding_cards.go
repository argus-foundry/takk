package board

import (
	"context"
	"database/sql"
	"encoding/json"
)

const ExamplePostPrompt = "Use the board_post tool to post a sample decision titled “Trying out my board” with two options, a recommendation, and a reason. If decisions are disabled, use board_list to find an enabled kind and post a sample item of that kind."

const (
	RoutingQuestion = "Which board should agents post to?"
	ThemeQuestion   = "Open Settings and try a different theme."
)

func (s *Service) postSetupCard(ctx context.Context, tx *sql.Tx, b boardRecord, step string, p SetupPreferences) (Item, error) {
	return s.postOnBoard(ctx, tx, setupActor, b, setupCard(step, p))
}

func setupCard(step string, p SetupPreferences) PostInput {
	switch step {
	case setupStart:
		return setupDecision("Set up your preferences now?",
			"Choose how your board works. The defaults work out of the box, so you can defer this and come back anytime.",
			"yes", "Start here to see the available settings.",
			Option{ID: "yes", Label: "Yes"}, Option{ID: "hell-yes", Label: "Hell yes"})
	case setupTrial:
		return setupAction("Open Claude and ask it to add something to your board.",
			"Use the project you ran quickstart from. This card closes when an agent posts its first item.",
			ExamplePostPrompt)
	case setupTheme:
		return setupAction(ThemeQuestion,
			"Use the gear in Decide to open Settings, pick a theme under Appearance and save it. This card closes when your theme changes.", "")
	case setupComplete:
		return PostInput{Kind: "fyi", Subject: "You're set up", Body: "Claude can post to your board. Open Decide whenever you’re ready to respond."}
	default:
		return p.Card(step, p)
	}
}

func setupDecision(subject, body, recommended, reason string, options ...Option) PostInput {
	raw, _ := json.Marshal(Options{Options: options, Recommended: recommended, Reason: reason})
	return PostInput{Kind: "decision", Subject: subject, Body: body, Fields: map[string]json.RawMessage{"options": raw}}
}

func setupAction(subject, body, command string) PostInput {
	fields := map[string]json.RawMessage{"blocking": json.RawMessage("false")}
	if command != "" {
		fields["command"], _ = json.Marshal(command)
	}
	return PostInput{Kind: "action", Subject: subject, Body: body, Fields: fields}
}
