package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func TestIntegrationScopesAndRestrictedJSON(t *testing.T) {
	f := setup(t)
	token := must(f.service.CreateToken(context.Background(), board.Principal{ID: "integration", Role: board.Integration,
		Grants: board.GrantRead | board.GrantCreateBoard | board.GrantManageBoard | board.GrantPost | board.GrantUpdate | board.GrantInbox,
	}, time.Time{}, 0))
	integration, admin, agent, human := bearer(token.Secret), bearer(f.admin), bearer(f.agent), bearer(f.human)
	callBoard := func(name string, headers map[string]string) board.Board {
		t.Helper()
		return decode[board.Board](t, f.call(t, "POST", "/api/v1/boards", 201,
			map[string]any{"name": name, "external_key": name}, headers).Body)
	}
	first := callBoard("first", integration)
	second := callBoard("second", integration)
	private := callBoard("private", admin)
	privatePath := fmt.Sprintf("/api/v1/boards/%d", private.ID)
	f.call(t, "PUT", privatePath+"/members/integration", 204, map[string]bool{"allowed": true}, admin)
	for _, b := range []board.Board{first, second, private} {
		path := fmt.Sprintf("/api/v1/boards/%d", b.ID)
		f.call(t, "PUT", path+"/members/human", 204, map[string]bool{"allowed": true}, admin)
		owner := integration
		input := board.PostInput{Kind: "decision", Subject: "Decide"}
		if b.ID == private.ID {
			owner = admin
			input.Assignee = "integration"
		}
		item := decode[board.Item](t, f.call(t, "POST", path+"/items", 201, input, owner).Body)
		f.call(t, "POST", path+"/responses", 200, map[string]any{"actions": []board.Response{{
			ActionID: "answer", ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Note: "Proceed",
		}}}, human)
	}
	privateInbox := decode[struct{ Notices []board.Notice }](t, f.call(t, "GET",
		fmt.Sprintf("/api/v1/inbox?board_id=%d", private.ID), 200, nil, integration).Body)
	if len(privateInbox.Notices) != 1 || privateInbox.Notices[0].BoardID != private.ID {
		t.Fatalf("private recipient inbox = %+v", privateInbox)
	}
	f.call(t, "PUT", privatePath+"/members/integration", 204, map[string]bool{"allowed": false}, admin)
	inbox := decode[struct{ Notices []board.Notice }](t, f.call(t, "GET", "/api/v1/inbox", 200, nil, integration).Body)
	if len(inbox.Notices) != 2 || inbox.Notices[0].BoardID != first.ID || inbox.Notices[1].BoardID != second.ID {
		t.Fatalf("cross-board inbox = %+v", inbox)
	}
	acked := decode[struct{ Acknowledged int }](t, f.call(t, "POST", "/api/v1/inbox/ack", 200,
		map[string]any{"notice_ids": []int64{inbox.Notices[0].ID, inbox.Notices[1].ID, privateInbox.Notices[0].ID}}, integration).Body)
	if acked.Acknowledged != 2 {
		t.Fatalf("acknowledged %d notices", acked.Acknowledged)
	}
	events := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?limit=3", 200, nil, integration).Body)
	more := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?cursor="+events.Cursor, 200, nil, integration).Body)
	if !events.More || len(events.Events) != 3 || more.More || len(more.Events) != 1 || more.Events[0].BoardID != second.ID {
		t.Fatalf("cross-board replay = %+v, %+v", events, more)
	}
	head := decode[map[string]string](t, f.call(t, "GET", "/api/v1/events/head", 200, nil, integration).Body)
	if len(head) != 1 || head["cursor"] != more.Cursor {
		t.Fatalf("cross-board head included an out-of-scope board: %v, want %q", head, more.Cursor)
	}
	f.call(t, "GET", fmt.Sprintf("/api/v1/events/head?board_id=%d", private.ID), 403, nil, integration)
	unassigned := must(f.service.CreateToken(t.Context(), board.Principal{
		ID: "unassigned", Role: board.Integration, Grants: board.GrantRead,
	}, time.Time{}, 0))
	unassignedAuth := bearer(unassigned.Secret)
	emptyHead := decode[map[string]string](t, f.call(t, "GET", "/api/v1/events/head", 200, nil, unassignedAuth).Body)
	emptyStream := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events", 200, nil, unassignedAuth).Body)
	if emptyHead["cursor"] == "" || emptyHead["cursor"] != emptyStream.Cursor || len(emptyStream.Events) != 0 || emptyStream.Resnapshot {
		t.Fatalf("head with no accessible boards = %v, stream = %+v", emptyHead, emptyStream)
	}
	firstItems := fmt.Sprintf("/api/v1/boards/%d/items", first.ID)
	history := decode[map[string]json.RawMessage](t, f.call(t, "GET", firstItems+"?order=recent_terminal", 200, nil, integration).Body)
	if len(history) != 2 || history["cursor"] == nil || history["items"] == nil {
		t.Fatalf("recent terminal response = %v", history)
	}
	f.call(t, "GET", privatePath+"/items?order=recent_terminal", 403, nil, integration)
	secondPath := fmt.Sprintf("/api/v1/events?board_id=%d&limit=1", second.ID)
	page := decode[board.EventPage](t, f.call(t, "GET", secondPath, 200, nil, integration).Body)
	if err := f.service.PruneEvents(context.Background(), page.Cursor); err != nil {
		t.Fatal(err)
	}
	initial := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?limit=1", 200, nil, integration).Body)
	retained := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?cursor="+initial.Cursor, 200, nil, integration).Body)
	if initial.Resnapshot || retained.Resnapshot || len(retained.Events) != 2 || retained.Events[1].BoardID != second.ID {
		t.Fatalf("initial scan of retained events = %+v, %+v", initial, retained)
	}
	firstPath := fmt.Sprintf("/api/v1/events?board_id=%d", first.ID)
	firstEvents := decode[board.EventPage](t, f.call(t, "GET", firstPath, 200, nil, integration).Body)
	if err := f.service.PruneEvents(context.Background(), firstEvents.Cursor); err != nil {
		t.Fatal(err)
	}
	gap := decode[board.EventPage](t, f.call(t, "GET", "/api/v1/events?cursor="+initial.Cursor, 200, nil, integration).Body)
	if !gap.Resnapshot {
		t.Fatalf("pruning the lower floor silently lost a quiet-board event: %+v", gap)
	}
	f.call(t, "GET", "/api/v1/inbox", 400, nil, agent)
	f.call(t, "POST", "/api/v1/boards/counts", 403, map[string]any{"board_ids": []int64{first.ID, private.ID}}, integration)
	f.call(t, "POST", "/api/v1/items/import", 403, map[string]any{"items": []board.Item{}}, integration)
	for _, role := range []board.Role{board.Agent, board.Human} {
		id := "privileged-" + string(role)
		credentials := must(f.service.CreateToken(t.Context(), board.Principal{ID: id, Role: role, Session: id,
			Grants: board.GrantRead | board.GrantCreateBoard | board.GrantManageBoard}, time.Time{}, 0))
		request := bearer(credentials.Secret)
		f.call(t, "PUT", fmt.Sprintf("/api/v1/boards/%d/members/%s", first.ID, id), 204, map[string]bool{"allowed": true}, admin)
		f.call(t, "POST", "/api/v1/items/import", 403, map[string]any{"items": []board.Item{}}, request)
		f.call(t, "PATCH", fmt.Sprintf("/api/v1/boards/%d", first.ID), 403, map[string]string{"title": "Forbidden"}, request)
		f.call(t, "POST", "/api/v1/boards", 403, map[string]string{"name": "Forbidden", "external_key": id}, request)
	}

	kind := board.Kind{Key: "host/task", Label: "Task", Purpose: "Track authored work", Initial: "open",
		States: []board.State{{Key: "open"}},
		Fields: []board.Field{{Key: "evidence", Type: board.FieldJSON, MaxBytes: 65536, IntegrationOnly: true}}}
	saved := decode[board.Kind](t, f.call(t, "POST", "/api/v1/kinds", 201, kind, admin).Body)
	if len(saved.Fields) != 1 || !saved.Fields[0].IntegrationOnly || saved.Fields[0].Type != board.FieldJSON {
		t.Fatalf("saved fields: %+v", saved.Fields)
	}
	path := fmt.Sprintf("/api/v1/boards/%d", first.ID)
	f.call(t, "PATCH", path+"/settings", 200, map[string]any{"kinds": []string{kind.Key}}, integration)
	f.call(t, "PUT", path+"/members/agent", 204, map[string]bool{"allowed": true}, integration)
	evidence := json.RawMessage(`{"proof":"` + strings.Repeat("x", 65524) + `"}`)
	input := board.PostInput{Kind: kind.Key, Subject: "Task", Fields: map[string]json.RawMessage{"evidence": evidence}}
	f.call(t, "POST", path+"/items", 403, input, agent)
	input.Fields = nil
	item := decode[board.Item](t, f.call(t, "POST", path+"/items", 201, input, agent).Body)
	itemPath := fmt.Sprintf("/api/v1/items/%d", item.ID)
	patch := map[string]any{"expected_revision": item.Revision, "fields": map[string]json.RawMessage{"evidence": evidence}}
	f.call(t, "PATCH", itemPath, 403, patch, agent)
	updated := decode[board.Item](t, f.call(t, "PATCH", itemPath, 200, patch, integration).Body)
	if string(updated.Fields["evidence"]) != string(evidence) {
		t.Fatalf("stored evidence length = %d", len(updated.Fields["evidence"]))
	}
	patch = map[string]any{"expected_revision": updated.Revision, "fields": map[string]any{"evidence": nil}}
	f.call(t, "PATCH", itemPath, 403, patch, agent)
}

func TestItemIDsSurviveDemoReset(t *testing.T) {
	f := setup(t)
	human, agent, admin := board.Bearer(f.human), board.Bearer(f.agent), bearer(f.admin)
	demo, _, err := f.service.PrepareDemo(t.Context(), agent, human)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := must(f.service.List(t.Context(), human, demo.ID, board.ListFilter{}))
	lastID := snapshot.Items[len(snapshot.Items)-1].ID
	if reset := must(f.service.ResetDemo(t.Context(), human)); !reset {
		t.Fatal("demo was not reset")
	}
	target := decode[board.Board](t, f.call(t, "POST", "/api/v1/boards", 201, map[string]string{"name": "New"}, admin).Body)
	path := fmt.Sprintf("/api/v1/boards/%d/items", target.ID)
	next := decode[board.Item](t, f.call(t, "POST", path, 201, board.PostInput{Kind: "fyi", Subject: "New item"}, admin).Body)
	if next.ID <= lastID {
		t.Fatalf("post reused a demo item ID: new=%d, deleted=%d", next.ID, lastID)
	}
	now := time.Now().UTC()
	receipt := board.ImportItem{Item: board.Item{ID: lastID, BoardID: target.ID, Kind: "fyi", KindVersion: 1,
		Subject: "Old item", State: "open", CreatedAt: now, UpdatedAt: now}}
	f.call(t, "POST", "/api/v1/items/import", 409, map[string]any{"items": []board.ImportItem{receipt}}, admin)
}
