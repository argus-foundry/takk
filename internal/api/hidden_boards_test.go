package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func TestHiddenBoardAccessChangesDuringHumanReview(t *testing.T) {
	f := setup(t)
	admin := bearer(f.admin)
	for _, name := range []string{"Parent", "Child"} {
		f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": name}, admin)
	}
	f.call(t, "PATCH", "/api/v1/boards/2", 200, map[string]any{"parent_board_id": 1}, admin)
	for _, id := range []int{1, 2} {
		path := fmt.Sprintf("/api/v1/boards/%d", id)
		f.call(t, "PUT", path+"/members/human", 204, map[string]any{"allowed": true}, admin)
		f.call(t, "POST", path+"/items", 201, board.PostInput{Kind: "decision", Subject: "Choose"}, admin)
	}
	integration := must(f.service.CreateToken(t.Context(), board.Principal{
		ID: "integration", Role: board.Integration, Grants: board.GrantRead | board.GrantRespond | board.GrantDelegate,
	}, time.Time{}, 0))
	reviewer := must(f.service.CreateToken(t.Context(), board.Principal{
		ID: "reviewer", Role: board.Human, Grants: board.GrantRead | board.GrantInbox,
	}, time.Time{}, 0))
	for _, id := range []string{"integration", "reviewer"} {
		f.call(t, "PUT", "/api/v1/boards/1/members/"+id, 204, map[string]any{"allowed": true}, admin)
	}
	f.call(t, "GET", "/api/v1/inbox?board_id=1", 200, nil, bearer(reviewer.Secret))
	ticketBody := map[string]any{"principal_id": "human", "board_ids": []int64{1, 2}}
	ticket := decode[struct{ Ticket string }](t,
		f.call(t, "POST", "/api/v1/human-tickets", 201, ticketBody, admin).Body)
	origin := map[string]string{"Origin": "http://127.0.0.1:7337"}
	exchanged := f.call(t, "POST", "/api/v1/human-sessions", 201, ticket, origin)
	session := decode[board.HumanSession](t, exchanged.Body)
	cookie := exchanged.Result().Cookies()[0]
	human := map[string]string{"Origin": origin["Origin"], "X-CSRF-Token": session.CSRF,
		"Cookie": cookie.Name + "=" + cookie.Value}
	selection := map[string]any{"board_ids": []int64{1}}
	pending := decode[struct{ Ticket string }](t,
		f.call(t, "POST", "/api/v1/human-tickets", 201, selection, bearer(f.human)).Body)
	response := map[string]any{"actions": []board.Response{
		{ItemID: 1, ActionID: "answer", ExpectedRevision: 1, Action: "answer", Note: "Approved"},
	}}
	for _, path := range []string{"/boards/1", "/boards/1/items", "/items/1", "/events?board_id=1"} {
		f.call(t, "GET", "/api/v1"+path, 200, nil, human)
	}
	f.call(t, "POST", "/api/v1/boards/counts", 200, selection, human)
	announcement := decode[board.Item](t, f.call(t, "POST", "/api/v1/boards/1/items", 201,
		board.PostInput{Kind: "fyi", Subject: "Already read"}, admin).Body)
	f.call(t, "POST", "/api/v1/boards/1/responses", 200, map[string]any{"actions": []board.Response{
		{ItemID: announcement.ID, ActionID: "dismiss", ExpectedRevision: announcement.Revision, Action: "dismiss"},
	}}, human)
	const receiptPath = "/api/v1/boards/1/receipts/dismiss"
	f.call(t, "GET", receiptPath, 200, nil, human)

	f.call(t, "PATCH", "/api/v1/boards/1", 200, map[string]any{"hidden": true}, admin)
	f.call(t, "POST", "/api/v1/human-sessions", 403, pending, origin)
	f.call(t, "GET", receiptPath, 403, nil, human)
	for _, path := range []string{"/boards/1", "/boards/1/items", "/boards/1/kinds",
		"/events?board_id=1", "/events/head?board_id=1"} {
		f.call(t, "GET", "/api/v1"+path, 403, nil, human)
	}
	for _, path := range []string{"/items/1", "/items/1/kind"} {
		f.call(t, "GET", "/api/v1"+path, 404, nil, human)
	}
	for _, field := range []string{"read", "deferred"} {
		f.call(t, "PATCH", "/api/v1/items/1/attention", 404, map[string]any{"expected_revision": 1, field: true}, human)
	}
	f.call(t, "POST", "/api/v1/boards/1/responses", 403, response, human)
	f.call(t, "POST", "/api/v1/boards/counts", 403, selection, human)
	f.call(t, "POST", "/api/v1/human-tickets", 403, ticketBody, admin)
	f.call(t, "GET", "/api/v1/inbox?board_id=1", 403, nil, bearer(reviewer.Secret))
	f.call(t, "GET", "/api/v1/items/1", 404, nil, bearer(f.human))

	roster := decode[struct{ Boards []board.Board }](t,
		f.call(t, "GET", "/api/v1/boards", 200, nil, human).Body)
	if len(roster.Boards) != 1 || roster.Boards[0].ID != 2 {
		t.Fatalf("human roster = %+v, want only the visible child", roster.Boards)
	}
	counts := decode[struct{ Boards []board.BoardCount }](t,
		f.call(t, "POST", "/api/v1/boards/counts", 200, map[string]any{}, human).Body)
	if len(counts.Boards) != 1 || counts.Boards[0].BoardID != 2 || counts.Boards[0].Open != 1 {
		t.Fatalf("human counts = %+v, want only the visible child's decision", counts.Boards)
	}
	f.call(t, "GET", "/api/v1/boards/2/items", 200, nil, human)
	found := decode[searchResults](t, f.call(t, "GET", "/api/v1/search?q=choose", 200, nil, human).Body)
	if len(found.Results) != 1 || found.Results[0].BoardID != 2 {
		t.Fatalf("human search = %+v, want only the visible child", found.Results)
	}
	found = decode[searchResults](t, f.call(t, "GET", "/api/v1/search?q=choose", 200, nil, admin).Body)
	if len(found.Results) != 2 {
		t.Fatalf("administrator search = %+v, want both boards", found.Results)
	}
	for _, privileged := range []map[string]string{admin, bearer(integration.Secret)} {
		f.call(t, "GET", "/api/v1/boards/1/items", 200, nil, privileged)
		f.call(t, "GET", "/api/v1/items/1", 200, nil, privileged)
		f.call(t, "POST", "/api/v1/boards/counts", 200, selection, privileged)
		f.call(t, "PATCH", "/api/v1/items/1/attention", 200,
			map[string]any{"as_human": "human", "expected_revision": 1, "read": true}, privileged)
	}

	f.call(t, "PATCH", "/api/v1/boards/1", 200, map[string]any{"hidden": false}, admin)
	f.call(t, "GET", "/api/v1/items/1", 200, nil, human)
	f.call(t, "GET", "/api/v1/boards/1/items", 200, nil, human)
	f.call(t, "GET", receiptPath, 200, nil, human)
	f.call(t, "POST", "/api/v1/boards/counts", 200, selection, human)
	result := decode[struct{ Results []board.ResponseResult }](t,
		f.call(t, "POST", "/api/v1/boards/1/responses", 200, response, human).Body)
	if len(result.Results) != 1 || result.Results[0].Receipt == nil || !result.Results[0].Receipt.Item.Terminal {
		t.Fatalf("answer after restoring visibility = %+v", result.Results)
	}
}

func TestHiddenBoardAllowsAdministrativeAssignmentAndTokenIssuance(t *testing.T) {
	f := setup(t)
	admin := bearer(f.admin)
	f.call(t, "POST", "/api/v1/boards", 201, map[string]any{"name": "Hidden"}, admin)
	f.call(t, "PUT", "/api/v1/boards/1/members/human", 204, map[string]any{"allowed": true}, admin)
	f.call(t, "PATCH", "/api/v1/boards/1", 200, map[string]any{"hidden": true}, admin)

	item := decode[board.Item](t, f.call(t, "POST", "/api/v1/boards/1/items", 201,
		board.PostInput{Kind: "decision", Subject: "Assigned decision", Assignee: "human"}, admin).Body)
	if item.Assignee != "human" {
		t.Fatalf("assigned decision = %+v", item)
	}
	expiry := time.Now().Add(time.Hour)
	operatorToken, err := f.service.CreateToken(t.Context(), board.Principal{
		ID: "human", Role: board.Human, Grants: board.GrantRead | board.GrantRespond,
	}, expiry, 1)
	if err != nil {
		t.Fatal(err)
	}
	scopedToken, err := f.service.IssueScopedToken(t.Context(), board.Bearer(f.admin), "human", 1, expiry)
	if err != nil {
		t.Fatal(err)
	}
	itemPath := fmt.Sprintf("/api/v1/items/%d", item.ID)
	for _, token := range []string{f.human, operatorToken.Secret, scopedToken.Secret} {
		f.call(t, "GET", itemPath, 404, nil, bearer(token))
	}
	f.call(t, "PATCH", "/api/v1/boards/1", 200, map[string]any{"hidden": false}, admin)
	for _, token := range []string{f.human, operatorToken.Secret, scopedToken.Secret} {
		f.call(t, "GET", itemPath, 200, nil, bearer(token))
	}
}
