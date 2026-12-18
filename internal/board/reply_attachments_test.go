package board_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"reflect"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

func TestReplyImagesFollowReceiptAndRedaction(t *testing.T) {
	ctx := t.Context()
	s, dbPath, agent, admin := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Review a screen", Body: "Old revision"}))
	reviewer := humanReviewer(t, s, admin, item.BoardID)
	browser := func() board.Credential {
		ticket := must(s.MintHumanTicket(ctx, reviewer, "", []int64{item.BoardID}))
		session, _, err := s.ExchangeHumanTicket(ctx, ticket, "http://localhost")
		if err != nil {
			t.Fatal(err)
		}
		return board.BrowserSession(session)
	}
	human, otherSession := browser(), browser()
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := s.StageReplyImage(ctx, human, item.BoardID, item.ID, item.Revision, "old-image", pngBytes.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := s.StageReplyImage(ctx, human, item.BoardID, item.ID, item.Revision, "abandoned", pngBytes.Bytes()); err != nil {
		t.Fatal(err)
	}
	db := must(store.Open(ctx, dbPath))
	defer db.Close()
	must(db.ExecContext(ctx, `UPDATE reply_attachments SET expires_at=? WHERE id='abandoned'`, time.Now().Add(-time.Minute).UnixNano()))
	expired := board.Response{ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "expired-reply",
		Action: "comment", AttachmentIDs: []string{"abandoned"}}
	if got := must(s.Resolve(ctx, human, item.BoardID, expired)); got.Outcome != "attachment_unavailable" {
		t.Fatalf("expired upload was usable: %+v", got)
	}
	_ = browser()
	var remains bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM reply_attachments WHERE id='abandoned')`).Scan(&remains); err != nil || remains {
		t.Fatalf("expired upload was not reclaimed: remains=%v err=%v", remains, err)
	}
	reply := board.Response{ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "image-reply",
		Action: "comment", AttachmentIDs: []string{"old-image"}}
	if got := must(s.Resolve(ctx, otherSession, item.BoardID, reply)); got.Outcome != "attachment_unavailable" {
		t.Fatalf("another session reused the staged upload: %+v", got)
	}
	accepted := must(s.Resolve(ctx, human, item.BoardID, reply))
	if accepted.Outcome != "commented" || len(accepted.Receipt.Attachments) != 1 {
		t.Fatalf("comment with image: %+v", accepted)
	}
	author := accepted.Receipt.PrincipalID
	got := must(s.GetReplyImage(ctx, agent, item.BoardID, author, reply.ActionID, "old-image"))
	if got.MediaType != "image/png" || !bytes.Equal(got.Data, pngBytes.Bytes()) {
		t.Fatal("the image changed during delivery")
	}
	if retry := must(s.Resolve(ctx, human, item.BoardID, reply)); !reflect.DeepEqual(retry, accepted) {
		t.Fatalf("exact response retry differs: %+v vs %+v", retry, accepted)
	}
	notices := must(s.Inbox(ctx, agent, item.BoardID, 10))
	if len(notices) != 1 || notices[0].Feedback[0].AttachmentCount != 1 {
		t.Fatalf("one notice with the image count expected: %+v", notices)
	}
	must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("New revision"), RedactPrevious: true}))
	if _, err := s.GetReplyImage(ctx, agent, item.BoardID, author, reply.ActionID, "old-image"); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("redacted image returned: %v", err)
	}
	retry := must(s.Resolve(ctx, human, item.BoardID, reply))
	if retry.Receipt == nil || len(retry.Receipt.Attachments) != 0 || !retry.Receipt.ItemRedacted {
		t.Fatalf("retry recovered deleted metadata: %+v", retry)
	}
	after := must(s.Inbox(ctx, agent, item.BoardID, 10))
	if len(after) != 1 || after[0].ID != notices[0].ID || after[0].Feedback[0].AttachmentCount != 0 {
		t.Fatalf("redaction changed notice identity or kept images: %+v", after)
	}
}
