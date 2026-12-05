package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/api"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type fixture struct {
	service             *board.Service
	agent, human, admin board.IssuedToken
}

func setup(t *testing.T) fixture {
	t.Helper()
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "board.sqlite"))
	must(t, err)
	t.Cleanup(func() { db.Close() })
	service, err := board.New(db, board.Settings{Mode: board.ProjectMode, AllowOverride: true})
	must(t, err)
	agent, err := service.CreateToken(ctx, board.Principal{ID: "agent", Role: board.Agent, Project: "project", Session: "session",
		Grants: board.GrantRead | board.GrantPost | board.GrantUpdate | board.GrantRespond | board.GrantCreateBoard | board.GrantInbox}, time.Time{}, 0)
	must(t, err)
	human, err := service.CreateToken(ctx, board.Principal{ID: "reviewer", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0)
	must(t, err)
	admin, err := service.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0)
	must(t, err)
	return fixture{service: service, agent: agent, human: human, admin: admin}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func connect(t *testing.T, transport sdk.Transport) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil)
	session, err := client.Connect(t.Context(), transport, nil)
	must(t, err)
	t.Cleanup(func() { session.Close() })
	if got := session.InitializeResult().ServerInfo.Name; got != brand.Name {
		t.Fatalf("server name = %q", got)
	}
	return session
}

func startHTTP(t *testing.T, f fixture) (*httptest.Server, *sdk.ClientSession) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHandler(f.service))
	api.Mount(mux, f.service)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, connectHTTP(t, server, f.agent.Secret)
}

func connectHTTP(t *testing.T, server *httptest.Server, secret string) *sdk.ClientSession {
	t.Helper()
	client := &http.Client{Transport: bearerTransport{next: server.Client().Transport, secret: secret}}
	return connect(t, &sdk.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: client, DisableStandaloneSSE: true})
}

type args = map[string]any

func call(t *testing.T, session *sdk.ClientSession, name string, arguments args) *sdk.CallToolResult {
	t.Helper()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	must(t, err)
	return result
}

func output[T any](t *testing.T, result *sdk.CallToolResult) T {
	t.Helper()
	raw, err := json.Marshal(result.StructuredContent)
	must(t, err)
	if result.IsError || string(raw) == "null" || len(result.Content) == 0 {
		t.Fatalf("unexpected tool result: %+v, content %v", result, result.Content)
	}
	var decoded T
	must(t, json.Unmarshal(raw, &decoded))
	return decoded
}

func requireError(t *testing.T, result *sdk.CallToolResult, message string) {
	t.Helper()
	if !result.IsError || len(result.Content) == 0 {
		t.Fatalf("expected error %q, got %+v", message, result)
	}
	if content, ok := result.Content[0].(*sdk.TextContent); !ok || !strings.Contains(content.Text, message) {
		t.Fatalf("expected error %q, got %+v", message, result.Content[0])
	}
}

func TestBoardTools(t *testing.T) {
	f := setup(t)
	_, session := startHTTP(t, f)
	catalog, err := session.ListTools(t.Context(), nil)
	must(t, err)
	if len(catalog.Tools) != 12 {
		t.Fatalf("tool count = %d", len(catalog.Tools))
	}
	for _, tool := range catalog.Tools {
		for _, scopedWord := range []string{brand.Name, "hera", "orchestrator", "coordinator"} {
			if !strings.HasPrefix(tool.Name, "board_") || strings.Contains(strings.ToLower(tool.Description), scopedWord) {
				t.Fatalf("unexpected tool identity %s", tool.Name)
			}
		}
	}

	created := output[board.Board](t, call(t, session, "board_create", args{"name": "manual", "select_for_session": true}))
	boards := output[struct{ Boards []board.Board }](t, call(t, session, "board_list_boards", nil))
	if len(boards.Boards) != 1 || boards.Boards[0] != created {
		t.Fatalf("boards = %+v", boards)
	}

	admin := board.Bearer(f.admin.Secret)
	_, err = f.service.ArchiveBoard(t.Context(), admin, created.ID)
	must(t, err)
	boards = output[struct{ Boards []board.Board }](t, call(t, session, "board_list_boards", nil))
	if len(boards.Boards) != 1 || !boards.Boards[0].Archived {
		t.Fatalf("archived board missing from discovery: %+v", boards)
	}
	if restored := output[board.Board](t, call(t, session, "board_unarchive", args{"board_id": created.ID})); restored.Archived || restored.ID != created.ID {
		t.Fatalf("board_unarchive = %+v", restored)
	}
	_, err = f.service.PublishKind(t.Context(), admin, board.Kind{Key: "test/check", Label: "Check", Purpose: "Confirm a release check.",
		Initial: "open", States: []board.State{{Key: "open"}, {Key: "resolved", Terminal: true}}})
	must(t, err)
	_, err = f.service.SetBoardKinds(t.Context(), admin, created.ID, []string{"decision", "action", "test/check"})
	must(t, err)
	catalogResult := output[struct {
		BoardID int64 `json:"board_id"`
		Kinds   []board.Kind
	}](t, call(t, session, "board_kinds", nil))
	if catalogResult.BoardID != created.ID || len(catalogResult.Kinds) != 3 || catalogResult.Kinds[2].Purpose != "Confirm a release check." {
		t.Fatalf("kinds = %+v", catalogResult)
	}

	decision := output[board.Item](t, call(t, session, "board_post", args{"kind": "decision", "subject": "Choose a rollout", "body": "Choose a rollout.",
		"fields": args{"options": board.Options{Options: []board.Option{{ID: "slow", Label: "Gradual"}, {ID: "fast", Label: "Immediate"}}, Recommended: "slow", Reason: "Limit impact."}}}))
	if decision.BoardID != created.ID || decision.Revision != 1 || decision.Fields["options"] == nil {
		t.Fatalf("post = %+v", decision)
	}
	edit := args{"item_id": decision.ID, "expected_revision": decision.Revision, "body": "Choose a rollout after the pilot."}
	updated := output[board.Item](t, call(t, session, "board_update", edit))
	if updated.Revision != 2 || updated.ID != decision.ID || updated.Body != edit["body"] ||
		string(updated.Fields["options"]) != string(decision.Fields["options"]) {
		t.Fatalf("update = %+v", updated)
	}
	requireError(t, call(t, session, "board_update", edit), board.ErrConflict.Error())
	response := args{"board_id": created.ID, "item_id": updated.ID, "expected_revision": updated.Revision, "action_id": "agent-answer", "action": "answer"}
	requireError(t, call(t, session, "board_resolve", response), board.ErrForbidden.Error())
	cleared := output[board.Item](t, call(t, session, "board_update", args{
		"item_id": updated.ID, "expected_revision": updated.Revision, "fields": args{"options": nil},
	}))
	if cleared.Revision != 3 || cleared.Fields["options"] != nil || cleared.Terminal {
		t.Fatalf("cleared options = %+v", cleared)
	}

	requireError(t, call(t, session, "board_post", args{"kind": "action", "subject": "Approve", "body": "Approve access."}), board.ErrInvalid.Error())
	action := output[board.Item](t, call(t, session, "board_post", args{"kind": "action", "subject": "Approve", "body": "Approve access.", "fields": args{"blocking": false}}))
	response = args{"board_id": created.ID, "item_id": action.ID, "expected_revision": action.Revision, "action_id": "finish", "action": "done"}
	for range 2 {
		resolved := output[board.ResponseResult](t, call(t, session, "board_resolve", response))
		if resolved.Receipt == nil || !resolved.Receipt.Item.Terminal {
			t.Fatalf("resolve = %+v", resolved)
		}
	}
	snapshot := output[board.Snapshot](t, call(t, session, "board_list", args{"board_id": created.ID, "kind": "action", "include_closed": true}))
	if len(snapshot.Items) != 1 || snapshot.Items[0].ID != action.ID || snapshot.Cursor == "" || snapshot.Counts.Closed != 1 {
		t.Fatalf("list = %+v", snapshot)
	}
	output[struct{ Selected bool }](t, call(t, session, "board_select", args{"board_id": 0}))
	defaultItem := output[board.Item](t, call(t, session, "board_post", args{"kind": "fyi", "subject": "Default", "body": "Default board."}))
	if defaultItem.BoardID == created.ID {
		t.Fatal("session selection was not cleared")
	}

	private, err := f.service.CreateBoard(t.Context(), admin, "private", false)
	must(t, err)
	requireError(t, call(t, session, "board_list", args{"board_id": private.ID}), board.ErrForbidden.Error())
}

type answerPage struct {
	board.EventPage
	Notices []board.Notice `json:"notices"`
}

func TestAnswers(t *testing.T) {
	f := setup(t)
	server, session := startHTTP(t, f)
	item := output[board.Item](t, call(t, session, "board_post", args{"kind": "decision", "subject": "Proceed", "body": "Can work proceed?"}))
	must(t, f.service.SetMembership(t.Context(), board.Bearer(f.admin.Secret), item.BoardID, f.human.PrincipalID, true))
	snapshot := output[board.Snapshot](t, call(t, session, "board_list", nil))
	argsAtHead := args{"board_id": item.BoardID, "cursor": snapshot.Cursor, "wait_seconds": 3}
	type pollResult struct {
		result *sdk.CallToolResult
		err    error
	}
	done := make(chan pollResult, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	go func() {
		r, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "board_answers", Arguments: argsAtHead})
		done <- pollResult{result: r, err: err}
	}()
	select {
	case response := <-done:
		t.Fatalf("poll returned before feedback or timeout: %+v", response)
	case <-time.After(100 * time.Millisecond):
	}
	note := strings.Repeat("Proceed. ", 40)
	submitDecideAnswer(t, f, server, item, note)
	finished := <-done
	must(t, finished.err)
	page := output[answerPage](t, finished.result)
	if len(page.Notices) != 1 || len(page.Events) != 1 || page.Cursor == snapshot.Cursor {
		t.Fatalf("answers = %+v", page)
	}
	must(t, session.Close())
	session = connectHTTP(t, server, f.agent.Secret)
	atHead := args{"board_id": item.BoardID, "cursor": page.Cursor}
	pending := output[answerPage](t, call(t, session, "board_answers", atHead))
	if len(pending.Events) != 0 || len(pending.Notices) != 1 || pending.Notices[0].ID != page.Notices[0].ID {
		t.Fatalf("pending = %+v", pending)
	}
	ref := pending.Notices[0].Feedback[0]
	receipt := output[board.Receipt](t, call(t, session, "board_receipt", args{"board_id": item.BoardID, "principal_id": ref.PrincipalID, "action_id": ref.ActionID}))
	if receipt.Note != note || !receipt.Item.Terminal {
		t.Fatalf("receipt = %+v", receipt)
	}
	must(t, f.service.PruneEvents(t.Context(), page.Cursor))
	gap := output[answerPage](t, call(t, session, "board_answers", args{"board_id": item.BoardID, "cursor": snapshot.Cursor}))
	if !gap.Resnapshot || len(gap.Notices) != 1 {
		t.Fatalf("gap = %+v", gap)
	}
	ack := output[struct{ Acknowledged int }](t, call(t, session, "board_acknowledge", args{"board_id": item.BoardID, "notice_ids": []int64{pending.Notices[0].ID}}))
	if ack.Acknowledged != 1 {
		t.Fatalf("ack = %+v", ack)
	}
	atHead["wait_seconds"] = 1
	start := time.Now()
	empty := output[answerPage](t, call(t, session, "board_answers", atHead))
	if time.Since(start) < time.Second || len(empty.Events) != 0 || len(empty.Notices) != 0 || empty.Cursor != page.Cursor {
		t.Fatalf("poll timed out early or returned unexpected output: %+v", empty)
	}
	atHead["wait_seconds"] = 31
	requireError(t, call(t, session, "board_answers", atHead), "wait_seconds")
	atHead["wait_seconds"] = -1
	requireError(t, call(t, session, "board_answers", atHead), "wait_seconds")
}

func submitDecideAnswer(t *testing.T, f fixture, server *httptest.Server, item board.Item, note string) {
	t.Helper()
	post := func(path string, body any, authorize func(*http.Request), want int) *http.Response {
		t.Helper()
		raw, err := json.Marshal(body)
		must(t, err)
		req, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/api/v1"+path, bytes.NewReader(raw))
		must(t, err)
		req.Header.Set("Content-Type", "application/json")
		authorize(req)
		res, err := server.Client().Do(req)
		must(t, err)
		t.Cleanup(func() { res.Body.Close() })
		if res.StatusCode != want {
			t.Fatalf("%s returned %d, want %d", path, res.StatusCode, want)
		}
		return res
	}
	ticketResponse := post("/human-tickets", args{"board_ids": []int64{item.BoardID}}, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+f.human.Secret)
	}, 201)
	var ticket struct {
		Ticket string `json:"ticket"`
	}
	must(t, json.NewDecoder(ticketResponse.Body).Decode(&ticket))
	exchange := post("/human-sessions", ticket, func(req *http.Request) {
		req.Header.Set("Origin", server.URL)
	}, 201)
	var session board.HumanSession
	must(t, json.NewDecoder(exchange.Body).Decode(&session))
	answer := board.Response{ActionID: "human-answer", ItemID: item.ID,
		ExpectedRevision: item.Revision, Action: "answer", Note: note}
	post(fmt.Sprintf("/boards/%d/responses", item.BoardID), args{"actions": []board.Response{answer}}, func(req *http.Request) {
		req.AddCookie(exchange.Cookies()[0])
		req.Header.Set("X-CSRF-Token", session.CSRF)
		req.Header.Set("Origin", server.URL)
	}, 200)
}

func TestTransportAuthorizationAndProxy(t *testing.T) {
	f := setup(t)
	server, session := startHTTP(t, f)
	response, err := server.Client().Get(server.URL + "/mcp")
	must(t, err)
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", response.StatusCode)
	}

	ctx, cancel := context.WithCancel(t.Context())
	handlerTransport, clientTransport := sdk.NewInMemoryTransports()
	proxyErr := make(chan error, 1)
	go func() {
		proxyErr <- Proxy(ctx, func(context.Context) (string, string, error) {
			return server.URL, f.agent.Secret, nil
		}, nil, handlerTransport)
	}()
	t.Cleanup(func() {
		cancel()
		must(t, <-proxyErr)
	})
	proxy := connect(t, clientTransport)
	item := output[board.Item](t, call(t, proxy, "board_post", args{"kind": "fyi", "subject": "Proxy", "body": "Sent through a proxy."}))
	snapshot := output[board.Snapshot](t, call(t, session, "board_list", nil))
	if len(snapshot.Items) != 1 || snapshot.Items[0].ID != item.ID {
		t.Fatalf("proxy snapshot = %+v", snapshot)
	}
	must(t, f.service.RevokeToken(t.Context(), f.agent.ID))
	if _, err := session.ListTools(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "Unauthorized") {
		t.Fatalf("revoked session returned %v", err)
	}
}
