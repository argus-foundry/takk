package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestUpdateExplainsChanges(t *testing.T) {
	f := setup(t)
	server, session := startHTTP(t, f)
	catalog, err := session.ListTools(t.Context(), nil)
	must(t, err)
	for _, tool := range catalog.Tools {
		if tool.Name != "board_update" {
			continue
		}
		for _, phrase := range []string{"change_note", "what changed and why", "reopen_answered", "stale"} {
			if !strings.Contains(tool.Description, phrase) {
				t.Errorf("board_update description lacks %q: %s", phrase, tool.Description)
			}
		}
		schema := strings.ToLower(must2(t, tool.InputSchema))
		for _, property := range []string{`"change_note"`, `"reopen_answered"`, `"redact_previous"`} {
			if !strings.Contains(schema, property) {
				t.Errorf("board_update schema lacks %s", property)
			}
		}
	}

	options := args{"options": []args{{"id": "slow", "label": "Gradual"}, {"id": "fast", "label": "Immediate"}}, "recommended": "slow", "reason": "Limit impact."}
	decision := output[board.Item](t, call(t, session, "board_post", args{"kind": "decision", "subject": "Choose a rollout", "body": "Before", "fields": args{"options": options}}))

	// Existing callers omit both fields.
	plain := output[board.Item](t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": decision.Revision, "body": "Plain edit"}))
	if plain.Revision != decision.Revision+1 || plain.ChangeRevision != plain.Revision {
		t.Fatalf("plain update = %+v", plain)
	}
	noted := output[board.Item](t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": plain.Revision,
		"body": "After", "change_note": "  The pilot moved to Monday.  "}))
	change, err := f.service.ItemChange(t.Context(), board.Bearer(f.agent.Secret), decision.ID)
	must(t, err)
	if change.Note != "The pilot moved to Monday." || change.Before.Body != "Plain edit" || change.After.Revision != noted.Revision {
		t.Fatalf("comparison = %+v", change)
	}
	requireError(t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": noted.Revision,
		"body": "Rejected", "change_note": strings.Repeat("x", 481)}), "change_note")

	// Reopen after the human answers.
	if err := f.service.SetMembership(t.Context(), board.Bearer(f.admin.Secret), decision.BoardID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	result, err := f.service.Resolve(t.Context(), board.Bearer(f.human.Secret), decision.BoardID, board.Response{ActionID: "human-answer",
		ItemID: decision.ID, ExpectedRevision: noted.Revision, Action: "answer", Choice: "fast"})
	must(t, err)
	if result.Outcome != "resolved" {
		t.Fatalf("answer = %+v", result)
	}
	closed := result.Receipt.Item
	requireError(t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": closed.Revision, "body": "Revised"}), board.ErrClosed.Error())
	reopened := output[board.Item](t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": closed.Revision,
		"body": "Revised", "reopen_answered": true, "change_note": "The pilot data changed the tradeoff."}))
	if reopened.Terminal || reopened.PriorAnswer == nil || reopened.PriorAnswer.ChoiceLabel != "Immediate" || !reopened.PriorAnswer.Stale {
		t.Fatalf("reopened = %+v", reopened)
	}
	human := connectHTTP(t, server, f.human.Secret)
	requireError(t, call(t, human, "board_update", args{"item_id": decision.ID, "expected_revision": reopened.Revision, "redact_previous": true}), board.ErrForbidden.Error())
	redacted := output[board.Item](t, call(t, session, "board_update", args{"item_id": decision.ID, "expected_revision": reopened.Revision, "redact_previous": true}))
	if !redacted.ChangeRedacted || redacted.Revision != reopened.Revision || redacted.PriorAnswer.ChoiceLabel != "" {
		t.Fatalf("redacted = %+v", redacted)
	}
}

func must2(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	must(t, err)
	return string(raw)
}
