package board_test

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func TestSentComments(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Status", Body: "The build is green"}))
	other := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Closing", Body: "Soon closed"}))
	mine := humanReviewer(t, s, admin, item.BoardID)
	list := func(cred board.Credential) []board.SentComment {
		return must(s.List(ctx, cred, item.BoardID, board.ListFilter{IncludeComments: true})).Comments
	}
	comment := func(to board.Item, id, note string) {
		t.Helper()
		got := must(s.Resolve(ctx, mine, to.BoardID, board.Response{ItemID: to.ID, ExpectedRevision: to.Revision, ActionID: id, Action: "comment", Note: note}))
		if got.Outcome != "commented" {
			t.Fatalf("comment: %+v", got)
		}
	}
	if got := list(mine); len(got) != 0 {
		t.Fatalf("comments before any: %+v", got)
	}
	// Another person on the same board sees only their own.
	second := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "second", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0)).Secret)
	if err := s.SetMembership(ctx, admin, item.BoardID, "second", true); err != nil {
		t.Fatal(err)
	}
	must(s.Resolve(ctx, second, item.BoardID, board.Response{ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "theirs", Action: "comment", Note: "Not yours"}))
	if got := list(second); len(got) != 1 || got[0].ActionID != "theirs" {
		t.Fatalf("the other person's own comment: %+v", got)
	}
	comment(item, "first", "Looks right")
	comment(item, "second", "One more thing")
	comment(other, "third", "Gone with the item")

	got := list(mine)
	if len(got) != 3 || got[0].Note != "Looks right" || got[1].Note != "One more thing" || got[0].ItemID != item.ID || got[0].ActionID != "first" || got[0].PrincipalID == "" || got[0].At.IsZero() {
		t.Fatalf("own comments, oldest first: %+v", got)
	}
	if plain := must(s.List(ctx, mine, item.BoardID, board.ListFilter{})); plain.Comments != nil {
		t.Fatalf("comments without asking: %+v", plain.Comments)
	}
	if theirs := list(agent); len(theirs) != 0 {
		t.Fatalf("another principal's comments: %+v", theirs)
	}
	must(s.Resolve(ctx, mine, other.BoardID, board.Response{ItemID: other.ID, ExpectedRevision: other.Revision, ActionID: "close", Action: "dismiss"}))
	if got := list(mine); len(got) != 2 {
		t.Fatalf("a closed item keeps its comments off the list: %+v", got)
	}
	for n := range 10 {
		comment(item, "more-"+string(rune('a'+n)), "Again")
	}
	if got := list(mine); len(got) != 10 || got[0].ActionID != "more-a" || got[9].ActionID != "more-j" {
		t.Fatalf("latest ten per item: %+v", got)
	}
}

func TestSentCommentsAfterRedaction(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Status", Body: "Secret wording"}))
	mine := humanReviewer(t, s, admin, item.BoardID)
	got := must(s.Resolve(ctx, mine, item.BoardID, board.Response{ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "quoted", Action: "comment", Note: "My own words",
		Annotations: []board.Annotation{{AnnotationID: "s1", Type: "DELETION", StartPath: "body", EndPath: "body", EndOffset: 6,
			SelectedTextHash: fmt.Sprintf("%x", sha256.Sum256([]byte("Secret"))), Suffix: " wording"}}}))
	if got.Outcome != "commented" {
		t.Fatalf("comment: %+v", got)
	}
	list := func() []board.SentComment {
		return must(s.List(ctx, mine, item.BoardID, board.ListFilter{IncludeComments: true})).Comments
	}
	if sent := list(); len(sent) != 1 || sent[0].Annotations[0].Quote != "Secret" {
		t.Fatalf("quoted comment: %+v", sent)
	}
	must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("New wording"), RedactPrevious: true}))
	if sent := list(); len(sent) != 1 || sent[0].Note != "My own words" || sent[0].Annotations[0].Quote != "" {
		t.Fatalf("redacted comment: %+v", sent)
	}
}
