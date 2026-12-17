package board_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

func TestPresetResponses(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	todo := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "todo", Subject: "Prepare release", Fields: map[string]json.RawMessage{"trigger": json.RawMessage(`"after approval"`)}}))
	action := must(s.Post(ctx, agent, todo.BoardID, board.PostInput{Kind: "action", Subject: "Review", Fields: map[string]json.RawMessage{"blocking": json.RawMessage("false")}}))
	decision := must(s.Post(ctx, agent, todo.BoardID, board.PostInput{Kind: "decision", Subject: "Choose", Fields: map[string]json.RawMessage{"options": json.RawMessage(`{"options":[{"id":"a","label":"First"},{"id":"b","label":"Second"}],"recommended":"a","reason":"smaller change","require_alternate_note":true}`)}}))
	for _, tc := range []struct {
		name                       string
		cred                       board.Credential
		item                       board.Item
		action, choice, note, want string
	}{
		{"reject dropping an action", admin, action, "dropped", "", "", "invalid"},
		{"deny an agent answer", agent, decision, "answer", "a", "", "forbidden"},
		{"require alternate note", admin, decision, "answer", "b", "", "invalid"},
		{"start todo", admin, todo, "start", "", "", "started"},
		{"save alternate answer", admin, decision, "answer", "b", "Better fit", "resolved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := must(s.Resolve(ctx, tc.cred, todo.BoardID, board.Response{ActionID: fmt.Sprintf("%s-%s-%s", tc.action, tc.choice, tc.want), ItemID: tc.item.ID,
				ExpectedRevision: tc.item.Revision, Action: tc.action, Choice: tc.choice, Note: tc.note}))
			if r.Outcome != tc.want {
				t.Fatalf("response: %+v", r)
			}
			if tc.want == "invalid" || tc.want == "forbidden" {
				if r.Receipt != nil {
					t.Fatal("rejected response received a receipt")
				}
			}
		})
	}
	started := must(s.GetItem(ctx, agent, todo.ID))
	if started.Terminal || started.StartedAt == nil || started.Revision != todo.Revision+1 || string(started.Fields["trigger"]) != `"after approval"` {
		t.Fatalf("todo: %+v", started)
	}
	reviewer := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "reviewer", Role: board.Human, Grants: board.GrantRespond}, time.Time{}, 0)).Secret)
	if err := s.SetMembership(ctx, admin, todo.BoardID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	if result := must(s.Resolve(ctx, reviewer, todo.BoardID, board.Response{ActionID: "reviewer-finish", ItemID: todo.ID, ExpectedRevision: started.Revision, Action: "done"})); result.Outcome != "forbidden" {
		t.Fatalf("reviewer completed assigned work: %+v", result)
	}
	if result := must(s.Resolve(ctx, agent, todo.BoardID, board.Response{ActionID: "finish", ItemID: todo.ID, ExpectedRevision: started.Revision, Action: "done"})); result.Outcome != "resolved" || result.Receipt.Item.Outcome != "done" {
		t.Fatalf("finish: %+v", result)
	}
	deferred := must(s.Defer(ctx, admin, action.ID, action.Revision, true))
	if deferred.DeferredAt == nil || deferred.AttentionUnread || deferred.Revision != action.Revision {
		t.Fatalf("defer: %+v", deferred)
	}
	body := "Changed"
	updated := must(s.Update(ctx, agent, action.ID, action.Revision, board.UpdateInput{Body: &body}))
	if updated.DeferredAt == nil || updated.AttentionUnread {
		t.Fatalf("update dropped deferral: %+v", updated)
	}
	if _, err := s.Defer(ctx, admin, action.ID, action.Revision, false); !errors.Is(err, board.ErrConflict) {
		t.Fatalf("stale restore: %v", err)
	}
}

func TestAnnotationAndReceiptAtomicity(t *testing.T) {
	ctx := context.Background()
	db := must(store.Open(ctx, filepath.Join(t.TempDir(), "board.sqlite")))
	defer db.Close()
	s := must(board.New(db, board.Settings{Mode: board.NamedMode, Name: "test", AllowOverride: true}))
	a := must(s.CreateToken(ctx, board.Principal{ID: "admin", Role: board.Administrator}, time.Time{}, 0))
	admin := board.Bearer(a.Secret)
	i := must(s.Post(ctx, admin, 0, board.PostInput{Kind: "decision", Subject: "Decide", Body: "A **🌊 wave** arrived."}))
	must(s.SetRead(ctx, admin, i.ID, i.Revision, true))
	annotation := board.Annotation{AnnotationID: "s1", Type: "DELETION", StartPath: "body", EndPath: "body", StartOffset: 2, EndOffset: 9,
		SelectedTextHash: fmt.Sprintf("%x", sha256.Sum256([]byte("🌊 wave"))), Prefix: "A ", Suffix: " arrived."}
	response := board.Response{ActionID: "annotation", ItemID: i.ID, ExpectedRevision: i.Revision, Action: "comment", Annotations: []board.Annotation{annotation}}
	invalid := response
	badAnnotation := annotation
	badAnnotation.StartOffset = 3
	invalid.Annotations = []board.Annotation{badAnnotation}
	if result := must(s.Resolve(ctx, admin, i.BoardID, invalid)); result.Outcome != "invalid" || len(result.AnnotationOutcomes) != 1 {
		t.Fatalf("invalid range: %+v", result)
	}
	before := must(s.List(ctx, admin, i.BoardID, board.ListFilter{})).Cursor
	must(db.ExecContext(ctx, `CREATE TRIGGER reject_notice BEFORE INSERT ON notices BEGIN SELECT RAISE(ABORT,'test rollback'); END`))
	answer := board.Response{ActionID: "answer", ItemID: i.ID, ExpectedRevision: i.Revision, Action: "answer", Choice: "Yes"}
	if _, err := s.Respond(ctx, admin, i.BoardID, []board.Response{response, answer}); err == nil {
		t.Fatal("injected failure was ignored")
	}
	if _, err := s.GetReceipt(ctx, admin, i.BoardID, "", response.ActionID); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("receipt survived rollback: %v", err)
	}
	if page := must(s.Events(ctx, admin, i.BoardID, before, 10)); len(page.Events) != 0 {
		t.Fatal("events survived rollback")
	}
	if item := must(s.GetItem(ctx, admin, i.ID)); item.Terminal || !item.Read || item.Revision != i.Revision {
		t.Fatalf("item changed on rollback: %+v", item)
	}
	must(db.ExecContext(ctx, `DROP TRIGGER reject_notice`))
	results := must(s.Respond(ctx, admin, i.BoardID, []board.Response{response, answer}))
	commented := results[0].Receipt
	if commented == nil || commented.Item.Terminal || !commented.Item.Read || commented.Item.Revision != i.Revision ||
		commented.Annotations[0].Quote != "🌊 wave" || commented.Item.Body != i.Body {
		t.Fatalf("comment: %+v", commented)
	}
	if notice := must(s.Inbox(ctx, admin, i.BoardID, 10)); len(notice) != 1 || len(notice[0].Feedback) != 2 {
		t.Fatalf("batch notice: %+v", notice)
	}
	if retry := must(s.Resolve(ctx, admin, i.BoardID, response)); retry.Outcome != "commented" || len(retry.AnnotationOutcomes) != 1 {
		t.Fatalf("replay: %+v", retry)
	}
	changed := response
	changed.Note = "Changed payload"
	if retry := must(s.Resolve(ctx, admin, i.BoardID, changed)); retry.Outcome != "conflict" {
		t.Fatalf("mutated retry: %+v", retry)
	}
	response.ActionID = "new-annotation"
	if rejected := must(s.Resolve(ctx, admin, i.BoardID, response)); rejected.Outcome != "closed" {
		t.Fatalf("new feedback on closed item: %+v", rejected)
	}
}

func TestUppercaseOptionIDs(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	posted, err := s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Choose", Fields: map[string]json.RawMessage{"options": json.RawMessage(`{"options":[{"id":"A","label":"First"},{"id":"B","label":"Second"}],"recommended":"A","reason":"smaller change"}`)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ choice, want string }{{"b", "invalid"}, {"B", "resolved"}} {
		choice, want := tc.choice, tc.want
		r := must(s.Resolve(ctx, admin, posted.BoardID, board.Response{ActionID: "answer-" + choice, ItemID: posted.ID, ExpectedRevision: posted.Revision, Action: "answer", Choice: choice}))
		if r.Outcome != want {
			t.Fatalf("choice %s: %+v", choice, r)
		}
	}
}
