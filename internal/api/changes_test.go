package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func TestItemChangeResource(t *testing.T) {
	f := setup(t)
	admin, agent, human := bearer(f.admin), bearer(f.agent), bearer(f.human)
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	options := func(ids ...string) map[string]any {
		var list []map[string]string
		for _, id := range ids {
			list = append(list, map[string]string{"id": id, "label": strings.ToUpper(id)})
		}
		return map[string]any{"options": map[string]any{"options": list, "recommended": ids[0], "reason": "first"}}
	}
	item := decode[board.Item](t, f.call(t, "POST", "/api/v1/boards/1/items", 201,
		map[string]any{"kind": "decision", "subject": "Pick", "body": "Old body", "fields": options("a", "b")}, agent).Body)
	path := fmt.Sprintf("/api/v1/items/%d", item.ID)

	// An item without a recorded edit has no indicator and no comparison.
	if raw := f.call(t, "GET", path, 200, nil, agent).Body.String(); strings.Contains(raw, "change_revision") || strings.Contains(raw, "change_unread") {
		t.Fatalf("unedited item: %s", raw)
	}
	f.call(t, "GET", path+"/change", 404, nil, agent)

	// An invalid note names change_note and the accepted shape.
	bad := f.call(t, "PATCH", path, 400, map[string]any{"expected_revision": item.Revision, "body": "New body", "change_note": strings.Repeat("x", 481)}, agent).Body.String()
	if !strings.Contains(bad, "change_note") || !strings.Contains(bad, "480 bytes") {
		t.Fatalf("invalid note error: %s", bad)
	}

	seen := decode[board.Item](t, f.call(t, "PATCH", path+"/attention", 200, map[string]any{"expected_revision": item.Revision, "read": true}, human).Body)
	edited := decode[board.Item](t, f.call(t, "PATCH", path, 200, map[string]any{"expected_revision": seen.Revision, "body": "New body",
		"fields": options("a", "c"), "change_note": "Replaced option b."}, agent).Body)
	if edited.ChangeRevision != edited.Revision || !edited.ChangeUnread {
		t.Fatalf("edited item: %+v", edited)
	}
	for _, auth := range []map[string]string{agent, human, admin} {
		change := decode[board.ItemChange](t, f.call(t, "GET", path+"/change", 200, nil, auth).Body)
		if change.Before.Revision != item.Revision || change.After.Revision != edited.Revision || change.Before.Body != "Old body" ||
			change.After.Body != "New body" || change.Note != "Replaced option b." || !change.Pending ||
			!strings.Contains(string(change.Before.Fields["options"]), `"b"`) || !strings.Contains(string(change.After.Fields["options"]), `"c"`) {
			t.Fatalf("comparison: %+v", change)
		}
	}
	list := f.call(t, "GET", "/api/v1/boards/1/items", 200, nil, human).Body.String()
	if !strings.Contains(list, `"change_unread":true`) || strings.Contains(list, "Old body") || strings.Contains(list, "Replaced option b.") {
		t.Fatalf("snapshot: %s", list)
	}
	events := f.call(t, "GET", "/api/v1/events?board_id=1", 200, nil, admin).Body.String()
	if strings.Contains(events, "Old body") || strings.Contains(events, "Replaced option b.") {
		t.Fatalf("events carry the comparison: %s", events)
	}

	// Access to the comparison follows access to the item.
	outsider := must(f.service.CreateToken(t.Context(), board.Principal{ID: "outsider", Role: board.Agent, Project: "elsewhere", Session: "other",
		Grants: board.GrantRead}, time.Time{}, 0))
	f.call(t, "GET", path, 404, nil, bearer(outsider.Secret))
	f.call(t, "GET", path+"/change", 404, nil, bearer(outsider.Secret))
	f.call(t, "GET", "/api/v1/items/999/change", 404, nil, admin)

	// The revision-checked read acknowledges the edit and keeps the comparison.
	f.call(t, "PATCH", path+"/attention", 409, map[string]any{"expected_revision": item.Revision, "read": true}, human)
	read := decode[board.Item](t, f.call(t, "PATCH", path+"/attention", 200, map[string]any{"expected_revision": edited.Revision, "read": true}, human).Body)
	if read.ChangeUnread || read.ChangeRevision != edited.Revision {
		t.Fatalf("acknowledged: %+v", read)
	}
	if change := decode[board.ItemChange](t, f.call(t, "GET", path+"/change", 200, nil, human).Body); change.Pending || change.Before.Body != "Old body" {
		t.Fatalf("acknowledged comparison: %+v", change)
	}

	// Reopen an answered decision through REST.
	answer := map[string]any{"actions": []map[string]any{{"action_id": "rest-answer", "item_id": item.ID, "expected_revision": read.Revision, "action": "answer", "choice": "c"}}}
	f.call(t, "POST", "/api/v1/boards/1/responses", 200, answer, human)
	closed := decode[board.Item](t, f.call(t, "GET", path, 200, nil, agent).Body)
	f.call(t, "PATCH", path, 409, map[string]any{"expected_revision": closed.Revision, "body": "Revised"}, agent)
	f.call(t, "PATCH", path, 400, map[string]any{"expected_revision": closed.Revision, "reopen_answered": true}, agent)
	reopened := decode[board.Item](t, f.call(t, "PATCH", path, 200, map[string]any{"expected_revision": closed.Revision, "body": "Revised", "reopen_answered": true}, agent).Body)
	if reopened.Terminal || reopened.PriorAnswer == nil || reopened.PriorAnswer.ChoiceLabel != "C" || reopened.PriorAnswer.ActionID != "rest-answer" {
		t.Fatalf("reopened: %+v", reopened)
	}
	if change := decode[board.ItemChange](t, f.call(t, "GET", path+"/change", 200, nil, human).Body); !change.Reopened || change.Before.Revision != closed.Revision {
		t.Fatalf("reopen comparison: %+v", change)
	}
	f.call(t, "PATCH", path, 403, map[string]any{"expected_revision": reopened.Revision, "redact_previous": true, "body": "Human edit"}, human)
	f.call(t, "PATCH", path, 400, map[string]any{"redact_previous": true}, human)
	f.call(t, "PATCH", path, 200, map[string]any{"expected_revision": reopened.Revision, "redact_previous": true}, human)
	raw := f.call(t, "GET", path+"/change", 200, nil, human).Body.String()
	if !strings.Contains(raw, `"redacted":true`) || strings.Contains(raw, `"before"`) || strings.Contains(raw, `"after"`) {
		t.Fatalf("redacted comparison: %s", raw)
	}
}
