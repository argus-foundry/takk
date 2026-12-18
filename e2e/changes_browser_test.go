//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

// TestDecideChangesInChromium covers an unread edit seen in a fresh session,
// a queued choice whose option disappears, and a reopened answered decision.
func TestDecideChangesInChromium(t *testing.T) {
	requireChromium(t)
	f, _ := setup(t)
	post := func(input args) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "POST", f.boardPath+"/items", f.admin, "", 201, input))
	}
	// markRead records that the human has seen the item, as Decide's Mark read does.
	markRead := func(item board.Item) board.Item {
		return decode[board.Item](t, f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/items/%d/attention", item.ID), f.human, "", 200,
			args{"expected_revision": item.Revision, "read": true}))
	}
	patch := func(item board.Item, input args) board.Item {
		input["expected_revision"] = item.Revision
		return decode[board.Item](t, f.rest(t, f.client, "PATCH", fmt.Sprintf("/api/v1/items/%d", item.ID), f.admin, "", 200, input))
	}
	revised := args{"options": board.Options{
		Options:     []board.Option{{ID: "canary", Label: "Canary first"}, {ID: "gradual", Label: "Gradual rollout"}},
		Recommended: "canary", Reason: "The pilot found a regression.",
	}}

	edited := markRead(post(decision("Which rollout should we use?")))
	edited = patch(edited, args{"body": "Choose a rollout plan.\nThe pilot found a regression.", "fields": revised,
		"change_note": "Added a canary option after the pilot."})

	queued := post(decision("When should we start?"))

	answered := post(decision("Should we keep the old flag?"))
	answer := args{"actions": []args{{"action_id": "browser-first-answer", "item_id": answered.ID, "expected_revision": answered.Revision,
		"action": "answer", "choice": "immediate"}}}
	f.rest(t, f.client, "POST", f.boardPath+"/responses", f.human, "", 200, answer)
	closed := decode[board.Item](t, f.rest(t, f.client, "GET", fmt.Sprintf("/api/v1/items/%d", answered.ID), f.admin, "", 200, nil))
	reopened := patch(closed, args{"reopen_answered": true, "fields": revised, "change_note": "Immediate is no longer safe."})

	sameTab := post(decision("Should we notify customers?"))
	readEdit := markRead(post(decision("Which region goes first?")))
	unseen := post(decision("Which team owns the rollout?"))
	unseen = patch(unseen, args{"body": "Name the owning team.", "change_note": "Edited before anyone looked."})
	readEdit = patch(readEdit, args{"body": "Pick the first region.", "change_note": "Clarified the question."})
	redactLive := post(args{"kind": "decision", "subject": "Redact a saved draft excerpt", "body": "private-draft-excerpt"})

	// A custom kind that, like the built-in kinds, becomes unread when edited.
	f.rest(t, f.client, "POST", "/api/v1/kinds", f.admin, "", 201, board.Kind{
		Key: "trial/note", Label: "Trial note", Purpose: "Records a trial note.", Initial: "open", UnreadOnEdit: true,
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "confirm", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}},
	})
	f.rest(t, f.client, "PATCH", f.boardPath+"/settings", f.admin, "", 200, args{"kinds": []string{"decision", "fyi", "action", "todo", "trial/note"}})
	custom := markRead(post(args{"kind": "trial/note", "subject": "Custom check", "body": "Before"}))
	custom = patch(custom, args{"body": "After", "change_note": "Clarified the check."})

	runBrowser(t, f, "decide-changes.cjs", args{
		"launch": f.reviewURL(t).String(), "admin": f.admin, "human": f.human,
		"edited": edited, "queued": queued, "reopened": reopened, "revised": revised,
		"sameTab": sameTab, "custom": custom, "readEdit": readEdit, "unseen": unseen, "redactLive": redactLive,
	})
}
