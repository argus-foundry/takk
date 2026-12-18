package board_test

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

func TestRedactWhileReopening(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	const secret = "old-snapshot-sentinel"
	i := must(s.Post(ctx, agent, 0, board.PostInput{
		Kind: "decision", Subject: secret, Body: secret,
		Fields: optionsField(strings.Replace(changeOptions, "Ship now", secret, 1)),
	}))
	human := humanReviewer(t, s, admin, i.BoardID)
	answer := board.Response{ItemID: i.ID, ExpectedRevision: i.Revision, ActionID: "redact-answer",
		Action: "answer", Choice: "ship", Note: "My independent answer"}
	saved := must(s.Resolve(ctx, human, i.BoardID, answer))
	if saved.Outcome != "resolved" || saved.Receipt == nil {
		t.Fatalf("answer: %+v", saved)
	}
	closed := must(s.GetItem(ctx, agent, i.ID))
	oldNotice := must(s.Inbox(ctx, agent, i.BoardID, 10))[0]
	if !strings.Contains(oldNotice.Summary, secret) {
		t.Fatalf("fixture did not capture old subject: %+v", oldNotice)
	}
	edited := must(s.Update(ctx, agent, i.ID, closed.Revision, board.UpdateInput{
		ReopenAnswered: true, RedactPrevious: true, Subject: text("Safe subject"), Body: text("Safe body"),
		Fields: optionsField(changeOptions), ChangeNote: secret,
	}))
	if !edited.ChangeRedacted || edited.RedactedThroughRevision != closed.Revision || edited.Terminal ||
		edited.PriorAnswer == nil || edited.PriorAnswer.ChoiceLabel != "" || edited.PriorAnswer.Note != answer.Note {
		t.Fatalf("redacted item: %+v", edited)
	}
	comparison := string(must(json.Marshal(must(s.ItemChange(ctx, agent, i.ID)))))
	if !strings.Contains(comparison, `"redacted":true`) || strings.Contains(comparison, `"before"`) ||
		strings.Contains(comparison, `"after"`) || strings.Contains(comparison, secret) {
		t.Fatalf("comparison: %s", comparison)
	}
	retry := must(s.Resolve(ctx, human, i.BoardID, answer))
	recovered := must(s.GetReceipt(ctx, agent, i.BoardID, saved.Receipt.PrincipalID, answer.ActionID))
	for _, receipt := range []board.Receipt{*retry.Receipt, recovered} {
		if !receipt.ItemRedacted || receipt.ActionID != answer.ActionID || receipt.Result != saved.Outcome ||
			receipt.Note != answer.Note || receipt.Choice != answer.Choice || receipt.Item.Revision != closed.Revision ||
			strings.Contains(string(must(json.Marshal(receipt))), secret) {
			t.Fatalf("receipt: %+v", receipt)
		}
	}
	notices := must(s.Inbox(ctx, agent, i.BoardID, 10))
	if len(notices) != 1 || notices[0].ID != oldNotice.ID ||
		notices[0].Feedback[0] != oldNotice.Feedback[0] || strings.Contains(notices[0].Summary, secret) {
		t.Fatalf("notice: %+v", notices)
	}
	next := must(s.Update(ctx, agent, i.ID, edited.Revision, board.UpdateInput{Body: text("Fresh edit")}))
	if next.ChangeRedacted || next.RedactedThroughRevision != closed.Revision ||
		must(s.ItemChange(ctx, agent, i.ID)).Before.Body != "Safe body" {
		t.Fatalf("later edit: %+v", next)
	}
}

func TestHumanRedactsClosedComparison(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	i := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Choose", Body: "Old text", Fields: optionsField(changeOptions)}))
	i = must(s.Update(ctx, agent, i.ID, i.Revision, board.UpdateInput{Body: text("New text")}))
	human := humanReviewer(t, s, admin, i.BoardID)
	redact := board.UpdateInput{RedactPrevious: true}
	if _, err := s.Update(ctx, admin, i.ID, i.Revision, redact); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("non-author: %v", err)
	}
	if _, err := s.Update(ctx, human, i.ID, i.Revision, board.UpdateInput{RedactPrevious: true, Body: text("Invalid edit")}); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("human edit: %v", err)
	}
	must(s.Resolve(ctx, human, i.BoardID, board.Response{ItemID: i.ID, ActionID: "close-for-redaction",
		ExpectedRevision: i.Revision, Action: "answer", Choice: "ship"}))
	closed := must(s.GetItem(ctx, human, i.ID))
	cursor := must(s.EventsHead(ctx, human, i.BoardID))
	if _, err := s.Update(ctx, human, i.ID, i.Revision, redact); !errors.Is(err, board.ErrConflict) {
		t.Fatalf("stale redaction: %v", err)
	}
	if _, err := s.Update(ctx, human, i.ID, 0, redact); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("missing revision: %v", err)
	}
	got := must(s.Update(ctx, human, i.ID, closed.Revision, redact))
	must(s.Update(ctx, human, i.ID, closed.Revision, redact))
	if !got.Terminal || got.Revision != closed.Revision || got.Outcome != closed.Outcome || got.UpdatedAt != closed.UpdatedAt ||
		got.ChangeUnread != closed.ChangeUnread || !got.ChangeRedacted || got.Body != "New text" {
		t.Fatalf("closed item changed beyond its comparison: %+v", got)
	}
	events := must(s.Events(ctx, human, i.BoardID, cursor, 10)).Events
	if len(events) != 1 || events[0].Revision != closed.Revision || events[0].Operation != "change_redacted" {
		t.Fatalf("redaction invalidation: %+v", events)
	}
}

func TestRedactionClearsStoredExcerptsAtomically(t *testing.T) {
	ctx := t.Context()
	s, path, agent, admin := fixture(t, board.ProjectMode)
	const secret = "copied-excerpt"
	i := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: secret, Body: secret + " nearby"}))
	other := must(s.Post(ctx, agent, i.BoardID, board.PostInput{Kind: "decision", Subject: "Unaffected subject"}))
	human := humanReviewer(t, s, admin, i.BoardID)
	comment := board.Response{
		ItemID: i.ID, ExpectedRevision: i.Revision, ActionID: "annotation-to-redact", Action: "comment",
		Annotations: []board.Annotation{{AnnotationID: "excerpt", Type: "COMMENT", StartPath: "body", EndPath: "body",
			EndOffset: len(secret), SelectedTextHash: fmt.Sprintf("%x", sha256.Sum256([]byte(secret))), Suffix: " nearby", Comment: "My comment"}},
	}
	results := must(s.Respond(ctx, human, i.BoardID, []board.Response{comment, {
		ItemID: other.ID, ExpectedRevision: other.Revision, ActionID: "keep-other-subject", Action: "comment", Note: "Other feedback",
	}}))
	if results[0].Receipt == nil || results[0].Receipt.Annotations[0].Quote != secret || results[1].Receipt == nil {
		t.Fatalf("fixture receipts: %+v", results)
	}
	db := must(store.Open(ctx, path))
	defer db.Close()
	imported := *results[0].Receipt
	imported.ActionID, imported.OriginalRevision, imported.Item.Revision = "imported-excerpt", 0, 0
	must(db.ExecContext(ctx, `INSERT INTO imported_receipts(board_id,actor_id,action_id,recipient,fingerprint,payload) VALUES(?,?,?,?,?,?)`,
		i.BoardID, imported.PrincipalID, imported.ActionID, i.Assignee, []byte{0}, string(must(json.Marshal(imported)))))

	cursor := must(s.EventsHead(ctx, agent, i.BoardID))
	must(db.ExecContext(ctx, `CREATE TRIGGER reject_redacted_notice BEFORE UPDATE OF payload ON notice_recipients
		BEGIN SELECT RAISE(ABORT,'injected redaction failure'); END`))
	update := board.UpdateInput{Subject: text("Safe"), Body: text("Safe"), RedactPrevious: true}
	if _, err := s.Update(ctx, agent, i.ID, i.Revision, update); err == nil {
		t.Fatal("notice failure should abort redaction")
	}
	if got := must(s.GetItem(ctx, agent, i.ID)); got.Body != i.Body || got.ChangeRedacted {
		t.Fatalf("rollback changed the item: %+v", got)
	}
	if events := must(s.Events(ctx, agent, i.BoardID, cursor, 10)); len(events.Events) != 0 {
		t.Fatalf("rollback emitted an invalidation: %+v", events)
	}
	if got := must(s.GetReceipt(ctx, human, i.BoardID, "", comment.ActionID)); got.Annotations[0].Quote != secret {
		t.Fatalf("rollback changed the receipt: %+v", got)
	}
	must(db.ExecContext(ctx, `DROP TRIGGER reject_redacted_notice`))
	must(s.Update(ctx, agent, i.ID, i.Revision, update))
	for _, id := range []string{comment.ActionID, imported.ActionID} {
		r := must(s.GetReceipt(ctx, human, i.BoardID, "", id))
		a := r.Annotations[0]
		if !r.ItemRedacted || r.Item.Subject != "" || r.Item.Body != "" || !r.AnnotationSourcesRedacted || a.Quote != "" ||
			a.Suffix != "" || a.SelectedTextHash != "" || a.Comment != "My comment" {
			t.Fatalf("redacted receipt: %+v", r)
		}
	}
	notices := must(s.Inbox(ctx, agent, i.BoardID, 10))
	if len(notices) != 1 || strings.Contains(notices[0].Summary, secret) || !strings.Contains(notices[0].Summary, other.Subject) || len(notices[0].Feedback) != 2 {
		t.Fatalf("redacted mixed notice: %+v", notices)
	}
	for _, table := range []string{"items", "receipts", "imported_receipts", "notice_recipients"} {
		var copies int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE instr(payload,?)>0", secret).Scan(&copies); err != nil || copies != 0 {
			t.Fatalf("stored copies in %s = %d, %v", table, copies, err)
		}
	}
}

func TestRedactionClearsImportedItemExcerpts(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	now := time.Now().UTC()
	const excerpt = "legacy-private-excerpt"
	input := board.Item{ID: 900, BoardID: b.ID, Kind: "decision", KindVersion: 2, Subject: "Imported",
		Body: excerpt, State: "open", Revision: 5, CreatedAt: now, UpdatedAt: now, Author: "agent", AuthorPrincipal: "agent",
		Assignee: "agent", Annotations: []board.Annotation{{AnnotationID: "legacy", Quote: excerpt, Comment: "Historical feedback"}},
	}
	i := must(s.ImportItems(ctx, admin, []board.ImportItem{{Item: input}}))[0]
	human := humanReviewer(t, s, admin, b.ID)
	edited := must(s.Update(ctx, agent, i.ID, i.Revision, board.UpdateInput{Body: text("Current text")}))
	newer := board.Response{ItemID: i.ID, ExpectedRevision: edited.Revision, ActionID: "newer-snapshot", Action: "comment", Note: "New feedback"}
	result := must(s.Resolve(ctx, human, b.ID, newer))
	if result.Receipt == nil || result.Receipt.Item.Annotations[0].Quote != excerpt {
		t.Fatalf("the newer snapshot must contain a legacy excerpt before redaction: %+v", result)
	}
	got := must(s.Update(ctx, agent, i.ID, edited.Revision, board.UpdateInput{RedactPrevious: true}))
	receipt := must(s.GetReceipt(ctx, human, b.ID, "", newer.ActionID))
	for _, item := range []board.Item{got, receipt.Item} {
		if item.Body != "Current text" || !item.AnnotationSourcesRedacted || item.Annotations[0].Comment != "Historical feedback" ||
			strings.Contains(string(must(json.Marshal(item))), excerpt) {
			t.Fatalf("imported excerpt survived or new content was dropped: %+v", item)
		}
	}
	if receipt.ItemRedacted || receipt.Note != newer.Note {
		t.Fatalf("newer authored snapshot or comment changed: %+v", receipt)
	}
}
