package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func TestBoardParityMutations(t *testing.T) {
	f := setup(t)
	admin, agent := bearer(f.admin), bearer(f.agent)
	call := func(method, path string, status int, input any, auth map[string]string) map[string]any {
		t.Helper()
		return decode[map[string]any](t, f.call(t, method, "/api/v1"+path, status, input, auth).Body)
	}
	call("POST", "/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	kind := map[string]any{
		"key": "test/task", "label": "Task", "purpose": "Track work", "initial": "open",
		"states": []map[string]any{{"key": "open"}, {"key": "closed", "terminal": true}},
		"fields": []map[string]any{
			{"key": "evidence", "type": "json", "integration_only": true},
			{"key": "state", "type": "text", "integration_only": true},
		},
		"transitions": []map[string]any{
			{"key": "done", "from": "open", "to": "closed", "roles": []string{"human", "agent", "integration"},
				"feedback": "transition", "silent_roles": []string{"agent", "integration", "administrator"}},
		},
	}
	call("POST", "/kinds", 201, kind, admin)
	latest := call("POST", "/kinds", 201, kind, admin)
	other := call("POST", "/boards", 201, map[string]any{"name": "Other", "external_key": "other"}, admin)
	f.call(t, "PATCH", fmt.Sprintf("/api/v1/boards/%.0f/settings", other["id"]), 200, map[string]any{"kinds": []string{"test/task"}}, admin)
	item := call("POST", "/boards/1/items", 201, map[string]any{"kind": "decision", "subject": "Work", "fields": map[string]any{
		"options": map[string]any{"options": []map[string]string{{"id": "a", "label": "A"}, {"id": "b", "label": "B"}}},
	}}, agent)
	path := fmt.Sprintf("/items/%.0f", item["id"])
	call("PATCH", path, 400, map[string]any{"expected_revision": 1, "kind": "test/task"}, admin)
	call("PATCH", path, 400, map[string]any{"expected_revision": 1, "kind": "action"}, admin)
	f.call(t, "PATCH", "/api/v1/boards/1/settings", 200, map[string]any{"kinds": []string{"test/task", "decision"}}, admin)
	before := call("PATCH", path+"/attention", 200, map[string]any{"expected_revision": 1, "deferred": true}, admin)
	call("PATCH", path, 403, map[string]any{"expected_revision": 1, "kind": "test/task"}, agent)
	converted := call("PATCH", path, 200, map[string]any{"expected_revision": 1, "kind": "test/task"}, admin)
	if converted["kind"] != "test/task" || converted["kind_version"] != latest["version"] || converted["fields"] != nil ||
		converted["revision"] != float64(2) || converted["deferred_at"] != before["deferred_at"] || converted["created_at"] != item["created_at"] {
		t.Fatalf("conversion = %v", converted)
	}
	call("PATCH", path+"/attention", 200, map[string]any{"expected_revision": 2, "deferred": false}, admin)
	call("PATCH", path+"/attention", 200, map[string]any{"expected_revision": 2, "read": true, "as_human": "human"}, admin)
	patch := map[string]any{"expected_revision": 2, "integration_only_update": true, "expected_generation": 0,
		"fields": map[string]any{"evidence": 1}}
	call("PATCH", path, 403, patch, agent)
	call("PATCH", path, 403, patch, bearer(f.human))
	call("PATCH", path, 403, map[string]any{"expected_revision": 2, "expected_generation": 0, "subject": "Agent edit"}, agent)
	observed := call("PATCH", path, 200, patch, admin)
	if observed["updated_at"] != converted["updated_at"] || observed["revision"] != float64(2) || observed["read"] != true ||
		observed["storage_generation"] != float64(1) {
		t.Fatalf("observation = %v", observed)
	}
	patch["fields"] = map[string]any{"evidence": 2}
	call("PATCH", path, 409, patch, admin)
	refreshed := call("PATCH", path, 200, map[string]any{"expected_revision": 2, "force_refresh": true}, admin)
	if refreshed["revision"] != float64(3) || refreshed["updated_at"] == observed["updated_at"] || refreshed["read"] != false {
		t.Fatalf("refresh = %v", refreshed)
	}
	close := map[string]any{"item_id": item["id"], "expected_revision": 3, "action": "done", "action_id": "close", "fields": map[string]any{"state": "done"}}
	result := call("POST", "/boards/1/responses", 200, map[string]any{"actions": []any{close}}, admin)["results"].([]any)[0].(map[string]any)
	receipt := result["receipt"].(map[string]any)
	closed := receipt["item"].(map[string]any)
	if receipt["original_updated_at"] != refreshed["updated_at"] || closed["resolved_by_role"] != "administrator" ||
		closed["terminal"] != true || closed["fields"].(map[string]any)["state"] != "done" {
		t.Fatalf("close = %v", result)
	}
	call("PATCH", path, 409, map[string]any{"expected_revision": 4, "kind": "decision"}, admin)
	inbox := call("GET", "/inbox?board_id=1", 200, nil, agent)
	if len(inbox["notices"].([]any)) != 0 {
		t.Fatalf("unexpected notice = %v", inbox)
	}
	events := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?board_id=1", 200, nil, admin).Body).Events
	if len(events) != 8 || events[4].Operation != "read" || events[4].PrincipalID != "human" || events[4].RelayedBy != "admin" ||
		events[5].Operation != "updated" || events[5].Revision != 2 || events[6].Operation != "updated" || events[6].Revision != 3 {
		t.Fatalf("mutation events = %+v", events)
	}
}

func TestBoardParityStartedTodoAndReadyCounts(t *testing.T) {
	f := setup(t)
	admin, agent, human := bearer(f.admin), bearer(f.agent), bearer(f.human)
	worker := must(f.service.CreateToken(t.Context(), board.Principal{ID: "worker", Role: board.Agent, Project: "project", Session: "worker",
		Grants: board.GrantRespond}, time.Time{}, 0))
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	post := func(input board.PostInput) board.Item {
		return decode[board.Item](t, f.call(t, "POST", "/api/v1/boards/1/items", 201, input, agent).Body)
	}
	run := func(action board.Response, auth map[string]string, humanID string) board.ResponseResult {
		body := map[string]any{"actions": []board.Response{action}, "as_human": humanID}
		return decode[struct{ Results []board.ResponseResult }](t,
			f.call(t, "POST", "/api/v1/boards/1/responses", 200, body, auth).Body).Results[0]
	}
	todo := post(board.PostInput{Kind: "todo", Subject: "Started work"})
	start := run(board.Response{ActionID: "start", ItemID: todo.ID, ExpectedRevision: todo.Revision, Action: "start"}, human, "")
	if start.Outcome != "started" {
		t.Fatalf("start = %+v", start)
	}
	f.call(t, "PATCH", fmt.Sprintf("/api/v1/items/%d", todo.ID), 400,
		map[string]any{"expected_revision": start.Receipt.Item.Revision, "kind": "fyi"}, admin)
	done := board.Response{ActionID: "done", ItemID: todo.ID, ExpectedRevision: start.Receipt.Item.Revision, Action: "done"}
	if result := run(done, admin, "human"); result.Outcome != "forbidden" {
		t.Fatalf("relayed close bypassed human ACL: %+v", result)
	}
	done.Action = "dropped"
	if result := run(done, bearer(worker.Secret), ""); result.Outcome != "forbidden" {
		t.Fatalf("unrelated worker drop = %+v", result)
	}
	if result := run(done, admin, ""); result.Outcome != "resolved" || result.Receipt.Item.ResolvedByRole != board.Administrator {
		t.Fatalf("admin drop = %+v", result)
	}
	mkAction := func(pending bool) board.Item {
		return post(board.PostInput{Kind: "action", Subject: "Run work", Fields: map[string]json.RawMessage{
			"blocking": json.RawMessage("false"), "trigger_pending": json.RawMessage(fmt.Sprint(pending)), "trigger": json.RawMessage(`"After deploy"`),
		}})
	}
	ready := mkAction(false)
	mkAction(true)
	deferred := mkAction(false)
	for _, patch := range []struct {
		item board.Item
		key  string
	}{{ready, "read"}, {deferred, "deferred"}} {
		f.call(t, "PATCH", fmt.Sprintf("/api/v1/items/%d/attention", patch.item.ID), 200,
			map[string]any{"expected_revision": patch.item.Revision, patch.key: true}, human)
	}
	counts := decode[struct{ Boards []board.BoardCount }](t,
		f.call(t, "POST", "/api/v1/boards/counts", 200, map[string]any{}, admin).Body).Boards[0]
	if got := counts.ByKind["action"]; got.Open != 2 || got.Deferred != 1 || got.Ready != 1 || got.Unread != 0 {
		t.Fatalf("action counts = %+v", got)
	}
}

func TestBoardParityIntegrationCannotBypassEditAccess(t *testing.T) {
	f := setup(t)
	admin, agent := bearer(f.admin), bearer(f.agent)
	writer := must(f.service.CreateToken(t.Context(), board.Principal{ID: "observer", Role: board.Integration, Grants: board.GrantRead | board.GrantUpdate}, time.Time{}, 0))
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", "/api/v1/boards/1/members/observer", 204, map[string]any{"allowed": true}, admin)
	f.call(t, "POST", "/api/v1/boards/1/items", 201, board.PostInput{Kind: "decision", Subject: "Original"}, agent)
	for _, patch := range []map[string]any{
		{"force_refresh": true, "subject": "Overwritten"},
		{"kind": "decision", "body": "Overwritten"},
		{"kind": "fyi", "subject": "Overwritten"},
	} {
		patch["expected_revision"] = 1
		f.call(t, "PATCH", "/api/v1/items/1", 403, patch, bearer(writer.Secret))
	}
	item := decode[board.Item](t, f.call(t, "GET", "/api/v1/items/1", 200, nil, admin).Body)
	if item.Subject != "Original" || item.Body != "" || item.Kind != "decision" || item.Revision != 1 {
		t.Fatalf("rejected edits changed item: %+v", item)
	}
}

func TestBoardParityHumanRelayDenied(t *testing.T) {
	f := setup(t)
	admin, agent := bearer(f.admin), bearer(f.agent)
	const boardPath = "/api/v1/boards/1"
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "POST", boardPath+"/items", 201, board.PostInput{Kind: "decision", Subject: "Original"}, agent)
	for _, caller := range []board.Principal{
		{ID: "relay-agent", Role: board.Agent, Project: "project", Session: "relay", Grants: board.GrantRespond | board.GrantDelegate},
		{ID: "relay-no-delegation", Role: board.Integration, Grants: board.GrantRespond},
	} {
		token := must(f.service.CreateToken(t.Context(), caller, time.Time{}, 0))
		f.call(t, "PUT", boardPath+"/members/"+caller.ID, 204, map[string]any{"allowed": true}, admin)
		f.call(t, "POST", boardPath+"/responses", 403, map[string]any{
			"as_human": "human", "actions": []board.Response{{ItemID: 1, ExpectedRevision: 1, ActionID: "relay", Action: "dismiss"}},
		}, bearer(token.Secret))
	}
	for _, target := range []string{"human", "agent"} {
		f.call(t, "POST", boardPath+"/responses", 403, map[string]any{
			"as_human": target, "actions": []board.Response{{ItemID: 1, ExpectedRevision: 1, ActionID: "relay", Action: "dismiss"}},
		}, admin)
		f.call(t, "PATCH", "/api/v1/items/1/attention", 403, map[string]any{
			"as_human": target, "expected_revision": 1, "read": true,
		}, admin)
	}
	item := decode[board.Item](t, f.call(t, "GET", "/api/v1/items/1", 200, nil, admin).Body)
	if item.Terminal || item.Read || item.Revision != 1 {
		t.Fatalf("denied relay changed item: %+v", item)
	}
}

func TestBoardParityHumanRelayAndDismiss(t *testing.T) {
	f := setup(t)
	admin, agent, human := bearer(f.admin), bearer(f.agent), bearer(f.human)
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	for _, input := range []map[string]string{{"kind": "decision", "subject": "Choice"}, {"kind": "fyi", "subject": "News"}} {
		f.call(t, "POST", "/api/v1/boards/1/items", 201, input, agent)
	}
	path := "/api/v1/boards/1/responses"
	actions := []map[string]any{{"item_id": 1, "expected_revision": 1, "action_id": "dismiss-1", "action": "dismiss"}}
	relay := map[string]any{"actions": actions, "as_human": "human"}
	f.call(t, "POST", path, 403, relay, human)
	first := decode[map[string]any](t, f.call(t, "POST", path, 200, relay, admin).Body)
	retry := decode[map[string]any](t, f.call(t, "POST", path, 200, map[string]any{"actions": actions}, human).Body)
	for _, got := range []map[string]any{first, retry} {
		r := got["results"].([]any)[0].(map[string]any)["receipt"].(map[string]any)
		item := r["item"].(map[string]any)
		if r["principal_id"] != "human" || r["relayed_by"] != "admin" || item["resolved_by_role"] != "human" || item["read"] != false {
			t.Fatalf("relayed receipt = %v", r)
		}
	}
	note := strings.Repeat("n", 65536)
	actions[0] = map[string]any{"item_id": 2, "expected_revision": 1, "action_id": "dismiss-2", "action": "dismiss", "note": note}
	got := decode[map[string]any](t, f.call(t, "POST", path, 200, map[string]any{"actions": actions}, admin).Body)
	r := got["results"].([]any)[0].(map[string]any)["receipt"].(map[string]any)
	if r["note"] != note || r["item"].(map[string]any)["resolved_by_role"] != "administrator" {
		t.Fatal("FYI dismissal did not preserve the note and role")
	}
	inbox := decode[map[string]any](t, f.call(t, "GET", "/api/v1/inbox?board_id=1", 200, nil, agent).Body)
	if len(inbox["notices"].([]any)) != 1 {
		t.Fatalf("notices = %v", inbox)
	}
}

func TestBoardParityPresetVersions(t *testing.T) {
	f := setup(t)
	admin, agent, human := bearer(f.admin), bearer(f.agent), bearer(f.human)
	const path = "/api/v1/boards/1"
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	f.call(t, "PUT", path+"/members/human", 204, map[string]any{"allowed": true}, admin)
	outsider := must(f.service.CreateToken(t.Context(), board.Principal{
		ID: "unrelated", Role: board.Agent, Project: "project", Session: "unrelated", Grants: board.GrantRespond,
	}, time.Time{}, 0))
	now := time.Now().UTC()
	var historical []board.ImportItem
	for index, kind := range []string{"decision", "fyi"} {
		historical = append(historical, board.ImportItem{Item: board.Item{ID: int64(index + 1), BoardID: 1,
			Kind: kind, KindVersion: 1, State: "open", Subject: "Old " + kind, CreatedAt: now, UpdatedAt: now}})
	}
	f.call(t, "POST", "/api/v1/items/import", 200, map[string]any{"items": historical}, admin)
	run := func(id int64, note string, auth map[string]string) board.ResponseResult {
		t.Helper()
		return decode[struct{ Results []board.ResponseResult }](t, f.call(t, "POST", path+"/responses", 200,
			map[string]any{"actions": []board.Response{{ItemID: id, ExpectedRevision: 1, ActionID: fmt.Sprintf("dismiss-%d", id), Action: "dismiss", Note: note}}}, auth).Body).Results[0]
	}
	if r := run(1, "", admin); r.Outcome != "invalid" {
		t.Fatalf("old decision acquired dismiss: %+v", r)
	}
	if r := run(2, "Note on old FYI", human); r.Outcome != "invalid" {
		t.Fatalf("old FYI acquired optional note: %+v", r)
	}
	for kind, version := range map[string]int{"decision": 2, "fyi": 2, "todo": 4} {
		item := decode[board.Item](t, f.call(t, "POST", path+"/items", 201,
			board.PostInput{Kind: kind, Subject: "New " + kind}, agent).Body)
		if item.KindVersion != version {
			t.Fatalf("new %s pinned version %d, want %d", kind, item.KindVersion, version)
		}
		if kind == "decision" {
			if r := run(item.ID, "", bearer(outsider.Secret)); r.Outcome != "forbidden" {
				t.Fatalf("unrelated agent dismissed decision: %+v", r)
			}
			if r := run(item.ID, "", admin); r.Outcome != "resolved" {
				t.Fatalf("admin decision dismiss: %+v", r)
			}
		}
	}
	inbox := decode[struct{ Notices []board.Notice }](t, f.call(t, "GET", "/api/v1/inbox?board_id=1", 200, nil, agent).Body)
	if len(inbox.Notices) != 0 {
		t.Fatalf("admin dismiss generated a notice: %+v", inbox)
	}
}

func TestBoardParityRekindRequiresInitialStateAndDismissNoteLimit(t *testing.T) {
	f := setup(t)
	admin, agent := bearer(f.admin), bearer(f.agent)
	const path = "/api/v1/boards/1"
	f.call(t, "POST", "/api/v1/boards/resolve", 200, map[string]any{}, agent)
	kind := board.Kind{Key: "test/staged", Label: "Staged", Purpose: "Track stages", Initial: "open",
		States: []board.State{{Key: "open"}, {Key: "review"}, {Key: "closed", Terminal: true}},
		Transitions: []board.Transition{
			{Key: "review", From: "open", To: "review", Roles: []board.Role{board.Agent}, Feedback: board.FeedbackTransition},
			{Key: "dismiss", From: "review", To: "closed", Roles: []board.Role{board.Agent}, Feedback: board.FeedbackTransition},
		},
	}
	f.call(t, "POST", "/api/v1/kinds", 201, kind, admin)
	f.call(t, "PATCH", path+"/settings", 200, map[string]any{"kinds": []string{"fyi", kind.Key}}, admin)
	item := decode[board.Item](t, f.call(t, "POST", path+"/items", 201, board.PostInput{Kind: kind.Key, Subject: "Staged"}, agent).Body)
	run := func(r board.Response) board.ResponseResult {
		t.Helper()
		return decode[struct{ Results []board.ResponseResult }](t, f.call(t, "POST", path+"/responses", 200,
			map[string]any{"actions": []board.Response{r}}, admin).Body).Results[0]
	}
	review := run(board.Response{ItemID: item.ID, ExpectedRevision: 1, ActionID: "review", Action: "review"})
	if review.Outcome != "transitioned" || review.Receipt.Item.StartedAt != nil {
		t.Fatalf("review = %+v", review)
	}
	f.call(t, "PATCH", fmt.Sprintf("/api/v1/items/%d", item.ID), 400, map[string]any{"expected_revision": 2, "kind": "fyi"}, admin)
	if r := run(board.Response{
		ItemID: item.ID, ExpectedRevision: 2, ActionID: "dismiss", Action: "dismiss", Note: strings.Repeat("n", 4097),
	}); r.Outcome != "invalid" {
		t.Fatalf("custom dismiss used the preset note limit: %+v", r)
	}
}
