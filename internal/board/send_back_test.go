package board_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

func postAction(t *testing.T, s *board.Service, cred board.Credential, subject string) board.Item {
	t.Helper()
	return must(s.Post(context.Background(), cred, 0, board.PostInput{Kind: "action", Subject: subject, Body: "Run the **check** today.",
		Fields: map[string]json.RawMessage{"blocking": json.RawMessage("true")}}))
}

func respond(s *board.Service, cred board.Credential, i board.Item, action, id, note string) board.ResponseResult {
	return must(s.Resolve(context.Background(), cred, i.BoardID, board.Response{ActionID: id, ItemID: i.ID, ExpectedRevision: i.Revision, Action: action, Note: note}))
}

func TestSendBackStateReasonCountsAndNotice(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postAction(t, s, agent, "Approve the purchase")
	person := humanReviewer(t, s, admin, posted.BoardID)
	if posted.KindVersion != 2 || !posted.AttentionUnread {
		t.Fatalf("posted: %+v", posted)
	}

	if r := respond(s, person, posted, "send_back", "blank", "  \n"); r.Outcome != "invalid" || r.Receipt != nil {
		t.Fatalf("send back without a reason: %+v", r)
	}
	if r := respond(s, agent, posted, "send_back", "agent-send", "no"); r.Outcome != "forbidden" {
		t.Fatalf("agent sent an action back: %+v", r)
	}
	if notices := must(s.Inbox(ctx, agent, posted.BoardID, 10)); len(notices) != 0 {
		t.Fatalf("rejected send backs made a notice: %+v", notices)
	}

	deferred := must(s.Defer(ctx, person, posted.ID, posted.Revision, true))
	sent := respond(s, person, deferred, "send_back", "send-1", "I can't approve this: the quote expired.")
	if sent.Outcome != "sent_back" || sent.Receipt == nil || sent.Receipt.Action != "send_back" {
		t.Fatalf("send back: %+v", sent)
	}
	item := sent.Receipt.Item
	if item.State != "returned" || item.Terminal || item.Outcome != "" || item.DeferredAt != nil || item.AttentionUnread ||
		item.Revision != posted.Revision+1 || item.SentBack == nil || item.SentBack.Note != "I can't approve this: the quote expired." ||
		item.SentBack.ActionID != "send-1" || item.SentBack.By == "" || item.SentBack.PrincipalID == "" || item.SentBack.At.IsZero() {
		t.Fatalf("sent back item: %+v %+v", item, item.SentBack)
	}
	if retry := respond(s, person, deferred, "send_back", "send-1", "I can't approve this: the quote expired."); retry.Outcome != "sent_back" || retry.Receipt.At != sent.Receipt.At {
		t.Fatalf("retry: %+v", retry)
	}
	if again := respond(s, person, item, "send_back", "send-2", "again"); again.Outcome != "invalid" {
		t.Fatalf("sent back twice: %+v", again)
	}

	list := must(s.List(ctx, agent, posted.BoardID, board.ListFilter{}))
	want := board.ItemCounts{Returned: 1}
	if list.Counts.ByKind["action"] != want || list.Counts.ItemCounts != want || len(list.Items) != 1 {
		t.Fatalf("counts: %+v", list.Counts)
	}
	if counts := must(s.BoardCounts(ctx, admin, []int64{posted.BoardID})); counts[0].ItemCounts != want {
		t.Fatalf("board counts: %+v", counts)
	}

	notices := must(s.Inbox(ctx, agent, posted.BoardID, 10))
	if len(notices) != 1 || len(notices[0].Feedback) != 1 || notices[0].Feedback[0].Result != "sent_back" {
		t.Fatalf("notices: %+v", notices)
	}
	for _, part := range []string{"SENT BACK", "NOT done", "the quote expired"} {
		if !strings.Contains(notices[0].Summary, part) {
			t.Fatalf("summary lacks %q: %s", part, notices[0].Summary)
		}
	}

	if hits := must(s.Search(ctx, admin, "purchase", 0)); len(hits) != 1 || !hits[0].SentBack || hits[0].Resolved {
		t.Fatalf("search: %+v", hits)
	}

	commented := respond(s, person, item, "comment", "more", "Ask finance.")
	if commented.Outcome != "commented" || commented.Receipt.Item.State != "returned" || commented.Receipt.Item.SentBack == nil {
		t.Fatalf("comment on a sent-back action: %+v", commented)
	}
	notices = must(s.Inbox(ctx, agent, posted.BoardID, 10))
	if len(notices) != 2 || !strings.Contains(notices[1].Summary, "still sent back") {
		t.Fatalf("comment notice: %+v", notices)
	}
}

func TestSendBackLongReasonIsMarkedCut(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postAction(t, s, agent, "Long reason")
	person := humanReviewer(t, s, admin, posted.BoardID)
	respond(s, person, posted, "send_back", "long", strings.Repeat("x", 3000))
	summary := must(s.Inbox(ctx, agent, posted.BoardID, 10))[0].Summary
	if !strings.Contains(summary, "board_receipt") || len(summary) > 1500 {
		t.Fatalf("summary: %d %s", len(summary), summary)
	}
}

func TestSendBackWithAnnotationOnly(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postAction(t, s, agent, "Annotated")
	person := humanReviewer(t, s, admin, posted.BoardID)
	annotation := board.Annotation{AnnotationID: "a1", Type: "COMMENT", StartPath: "body", EndPath: "body", StartOffset: 8, EndOffset: 13,
		SelectedTextHash: fmt.Sprintf("%x", sha256.Sum256([]byte("check"))), Prefix: "Run the ", Suffix: " today.", Comment: "Which check?"}
	r := must(s.Resolve(ctx, person, posted.BoardID, board.Response{ActionID: "note", ItemID: posted.ID, ExpectedRevision: posted.Revision, Action: "send_back", Annotations: []board.Annotation{annotation}}))
	if r.Outcome != "sent_back" || r.Receipt.Item.SentBack == nil || len(r.Receipt.Item.SentBack.Annotations) != 1 || r.Receipt.Item.SentBack.Annotations[0].Quote != "check" {
		t.Fatalf("annotation send back: %+v", r)
	}
	summary := must(s.Inbox(ctx, agent, posted.BoardID, 10))[0].Summary
	if !strings.Contains(summary, "board_receipt") {
		t.Fatalf("summary does not point at the reason: %s", summary)
	}
}

func TestSentBackReopensOnAuthoredEdit(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted := postAction(t, s, agent, "Grant access")
	person := humanReviewer(t, s, admin, posted.BoardID)
	item := respond(s, person, posted, "send_back", "send", "No such system.").Receipt.Item

	same := must(s.UpdateAuthored(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: &item.Body}))
	if same.State != "returned" || same.Revision != item.Revision || same.SentBack == nil {
		t.Fatalf("identical update reopened: %+v", same)
	}
	body := "Grant access to the *new* system."
	reopened := must(s.UpdateAuthored(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: &body}))
	if reopened.State != "open" || reopened.SentBack != nil || reopened.Read || !reopened.AttentionUnread || reopened.Revision != item.Revision+1 {
		t.Fatalf("reopened: %+v", reopened)
	}
	if counts := must(s.List(ctx, agent, item.BoardID, board.ListFilter{})).Counts; counts.Open != 1 || counts.Returned != 0 {
		t.Fatalf("counts: %+v", counts)
	}

	// A change to readiness alone is an agent update too, and needs a new revision.
	again := respond(s, person, reopened, "send_back", "send-again", "Later.").Receipt.Item
	waiting := must(s.UpdateAuthored(ctx, agent, again.ID, again.Revision, board.UpdateInput{Fields: map[string]json.RawMessage{
		"blocking": json.RawMessage("false"), "trigger": json.RawMessage(`"the system exists"`), "trigger_pending": json.RawMessage("true")}}))
	if waiting.State != "open" || waiting.SentBack != nil || waiting.Revision != again.Revision+1 {
		t.Fatalf("readiness edit: %+v", waiting)
	}
}

func TestSentBackEndings(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	first := postAction(t, s, agent, "Person changes their mind")
	person := humanReviewer(t, s, admin, first.BoardID)
	send := func(i board.Item) board.Item {
		return respond(s, person, i, "send_back", fmt.Sprintf("send-%d", i.ID), "Not now.").Receipt.Item
	}
	item := send(first)
	if r := respond(s, person, item, "dismiss", "person-dismiss", ""); r.Outcome != "forbidden" {
		t.Fatalf("person dismissed: %+v", r)
	}
	if r := respond(s, person, item, "done", "done-1", ""); r.Outcome != "resolved" || r.Receipt.Item.Outcome != "done" || r.Receipt.Item.SentBack != nil {
		t.Fatalf("done: %+v", r)
	}

	item = send(postAction(t, s, agent, "Agent finished it"))
	if r := respond(s, agent, item, "done", "done-2", ""); r.Outcome != "resolved" || r.Receipt.Item.SentBack != nil {
		t.Fatalf("agent done: %+v", r)
	}

	item = send(postAction(t, s, agent, "Agent replaced it"))
	before := len(must(s.Inbox(ctx, agent, item.BoardID, 100)))
	if r := respond(s, agent, item, "dismiss", "replaced", ""); r.Outcome != "resolved" || r.Receipt.Item.Outcome != "dismiss" || r.Receipt.Item.SentBack != nil {
		t.Fatalf("dismiss: %+v", r)
	}
	if after := len(must(s.Inbox(ctx, agent, item.BoardID, 100))); after != before {
		t.Fatal("dismiss made a notice")
	}

	open := postAction(t, s, agent, "Still open")
	if r := respond(s, agent, open, "dismiss", "open-dismiss", ""); r.Outcome != "invalid" {
		t.Fatalf("dismissed an open action: %+v", r)
	}
}

func TestCustomKindCannotDeclareAwaitsAgent(t *testing.T) {
	s, _, _, admin := fixture(t, board.ProjectMode)
	_, err := s.PublishKind(context.Background(), admin, board.Kind{Key: "trial/step", Label: "Step", Purpose: "Try", Initial: "open",
		States: []board.State{{Key: "open"}, {Key: "returned", AwaitsAgent: true}}})
	if !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("published: %v", err)
	}
}

func TestOpenActionsGainSendBack(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "board.sqlite")
	db := must(store.Open(ctx, path))
	s := must(board.New(db, board.Settings{Mode: board.NamedMode, Name: "test", AllowOverride: true}))
	admin := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0)).Secret)
	open := postAction(t, s, admin, "Posted before the upgrade")
	finished := postAction(t, s, admin, "Already done")
	respond(s, admin, finished, "done", "done", "")
	finished = must(s.GetItem(ctx, admin, finished.ID))
	open = must(s.SetRead(ctx, admin, open.ID, open.Revision, true))
	// Rewind to the database an earlier release left behind.
	var schema int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	must(db.ExecContext(ctx, `UPDATE items SET kind_version=1, payload=json_set(payload,'$.kind_version',1)`))
	must(db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schema-1)))
	db.Close()

	db = must(store.Open(ctx, path))
	defer db.Close()
	s = must(board.New(db, board.Settings{Mode: board.NamedMode, Name: "test", AllowOverride: true}))
	upgraded := must(s.GetItem(ctx, admin, open.ID))
	if upgraded.KindVersion != 2 || upgraded.Revision != open.Revision || !upgraded.Read || upgraded.State != "open" || !upgraded.UpdatedAt.Equal(open.UpdatedAt) {
		t.Fatalf("upgraded: %+v", upgraded)
	}
	if got := must(s.GetItem(ctx, admin, finished.ID)); got.KindVersion != 1 {
		t.Fatalf("a finished action changed version: %+v", got)
	}
	if r := respond(s, admin, upgraded, "send_back", "send", "Blocked."); r.Outcome != "sent_back" {
		t.Fatalf("send back after upgrade: %+v", r)
	}
}
