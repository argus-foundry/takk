package board_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/store"
)

const changeOptions = `{"options":[{"id":"ship","label":"Ship now"},{"id":"wait","label":"Wait a week"}],"recommended":"wait","reason":"safer"}`

func optionsField(raw string) map[string]json.RawMessage {
	return map[string]json.RawMessage{"options": json.RawMessage(raw)}
}

func text(value string) *string { return &value }

func humanReviewer(t *testing.T, s *board.Service, admin board.Credential, boardID int64) board.Credential {
	t.Helper()
	ctx := context.Background()
	reviewer := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "reviewer", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0)).Secret)
	if err := s.SetMembership(ctx, admin, boardID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	return reviewer
}

func TestLatestAuthoredComparison(t *testing.T) {
	ctx := context.Background()
	s, path, agent, admin := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Choose", Body: "Line one\nLine two", Fields: optionsField(changeOptions)}))
	if item.ChangeRevision != 0 || item.ChangeUnread {
		t.Fatalf("new item has a change indicator: %+v", item)
	}
	if _, err := s.ItemChange(ctx, agent, item.ID); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("comparison before any edit: %v", err)
	}
	item = must(s.SetRead(ctx, admin, item.ID, item.Revision, true))

	// Edit with a note.
	first := must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("Line one\nLine three"), ChangeNote: "  Replaced the second line.  "}))
	if first.Read || !first.AttentionUnread || first.ChangeRevision != first.Revision || !first.ChangeUnread {
		t.Fatalf("edited item: %+v", first)
	}
	change := must(s.ItemChange(ctx, agent, item.ID))
	if change.Before.Revision != item.Revision || change.After.Revision != first.Revision || change.Before.Body != "Line one\nLine two" ||
		change.After.Body != "Line one\nLine three" || change.Note != "Replaced the second line." || !change.Pending {
		t.Fatalf("first comparison: %+v", change)
	}
	if string(change.Before.Fields["options"]) != string(change.After.Fields["options"]) {
		t.Fatalf("options differ without an options edit: %+v", change)
	}

	// Another edit omits its note: the comparison covers only the latest edit.
	second := must(s.Update(ctx, agent, item.ID, first.Revision, board.UpdateInput{Subject: text("Choose carefully")}))
	change = must(s.ItemChange(ctx, agent, item.ID))
	if change.Before.Revision != first.Revision || change.Before.Subject != "Choose" || change.After.Subject != "Choose carefully" ||
		change.Before.Body != "Line one\nLine three" || change.Note != "" || change.After.Revision != second.Revision {
		t.Fatalf("second comparison: %+v", change)
	}

	// The comparison survives a restart.
	reopened := must(store.Open(ctx, path))
	defer reopened.Close()
	restarted := must(board.New(reopened, board.Settings{Mode: board.ProjectMode, Namespace: "test", Name: "default", AllowOverride: true}))
	if again := must(restarted.ItemChange(ctx, agent, item.ID)); again.After.Revision != second.Revision || again.Before.Subject != "Choose" {
		t.Fatalf("comparison after restart: %+v", again)
	}

	// Lists carry only the lightweight indicator.
	list := must(s.List(ctx, agent, item.BoardID, board.ListFilter{}))
	raw := must(json.Marshal(list))
	if strings.Contains(string(raw), "Line two") || strings.Contains(string(raw), "change_record") || strings.Contains(string(raw), `"before"`) {
		t.Fatalf("list payload leaks the comparison: %s", raw)
	}
	if got := list.Items[0]; got.ChangeRevision != second.Revision || !got.ChangeUnread {
		t.Fatalf("list indicator: %+v", got)
	}

	// Acknowledging at a stale revision conflicts and keeps the edit pending.
	if _, err := s.SetRead(ctx, admin, item.ID, first.Revision, true); !errors.Is(err, board.ErrConflict) {
		t.Fatalf("stale acknowledgment: %v", err)
	}
	if got := must(s.GetItem(ctx, agent, item.ID)); !got.ChangeUnread {
		t.Fatalf("stale acknowledgment cleared the edit: %+v", got)
	}
	acked := must(s.SetRead(ctx, admin, item.ID, second.Revision, true))
	if acked.ChangeUnread || acked.ChangeRevision != second.Revision {
		t.Fatalf("acknowledged item: %+v", acked)
	}
	if change := must(s.ItemChange(ctx, agent, item.ID)); change.Pending || change.Before.Subject != "Choose" {
		t.Fatalf("acknowledged comparison: %+v", change)
	}
}

func TestChangeNoteValidation(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Status", Body: "Before"}))
	edited := must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("After"), ChangeNote: "First note"}))
	for name, note := range map[string]string{
		"too long":  strings.Repeat("x", 481),
		"control":   "bad\x00note",
		"invalid":   string([]byte{0xff}),
		"escape":    "bad\x1bnote",
		"long trim": " " + strings.Repeat("é", 241) + " ",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Update(ctx, agent, item.ID, edited.Revision, board.UpdateInput{Body: text("Rejected"), ChangeNote: note})
			if !errors.Is(err, board.ErrInvalid) || !strings.Contains(err.Error(), "change_note") || !strings.Contains(err.Error(), "480 bytes") {
				t.Fatalf("invalid note: %v", err)
			}
		})
	}
	// Exactly 480 bytes after trimming is accepted.
	limit := must(s.Update(ctx, agent, item.ID, edited.Revision, board.UpdateInput{Body: text("Limit"), ChangeNote: "  " + strings.Repeat("y", 480) + "\n"}))
	if change := must(s.ItemChange(ctx, agent, item.ID)); len(change.Note) != 480 || change.After.Revision != limit.Revision {
		t.Fatalf("limit note: %+v", change)
	}
	// A blank note means no note.
	blank := must(s.Update(ctx, agent, item.ID, limit.Revision, board.UpdateInput{Body: text("Blank"), ChangeNote: "   "}))
	if change := must(s.ItemChange(ctx, agent, item.ID)); change.Note != "" || change.After.Revision != blank.Revision {
		t.Fatalf("blank note: %+v", change)
	}
	// A rejected edit with a stale revision leaves the comparison intact.
	if _, err := s.Update(ctx, agent, item.ID, edited.Revision, board.UpdateInput{Body: text("Stale"), ChangeNote: "stale"}); !errors.Is(err, board.ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	if _, err := s.Update(ctx, agent, item.ID, blank.Revision, board.UpdateInput{Subject: text(""), ChangeNote: "bad content"}); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("invalid content: %v", err)
	}
	if change := must(s.ItemChange(ctx, agent, item.ID)); change.After.Body != "Blank" || change.Note != "" {
		t.Fatalf("rejected edit changed the comparison: %+v", change)
	}
}

func TestUpdatesWithoutReviewableChanges(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	kind := board.Kind{Key: "host/check", Label: "Check", Purpose: "Check evidence", Initial: "open", UnreadOnEdit: true,
		States: []board.State{{Key: "open"}},
		Fields: []board.Field{{Key: "evidence", Type: board.FieldText, MaxBytes: 1024, IntegrationOnly: true}}}
	must(s.PublishKind(ctx, admin, kind))
	b := must(s.ResolveBoard(ctx, agent, 0))
	must(s.SetBoardKinds(ctx, admin, b.ID, []string{"decision", "action", "host/check"}))

	check := must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "host/check", Subject: "Check", Body: "Before"}))
	check = must(s.SetRead(ctx, admin, check.ID, check.Revision, true))
	check = must(s.Update(ctx, agent, check.ID, check.Revision, board.UpdateInput{Body: text("After"), ChangeNote: "kept"}))
	action := must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "action", Subject: "Act", Body: "Before",
		Fields: map[string]json.RawMessage{"blocking": json.RawMessage("false"), "trigger": json.RawMessage(`"after the build"`)}}))
	action = must(s.SetRead(ctx, admin, action.ID, action.Revision, true))
	action = must(s.Update(ctx, agent, action.ID, action.Revision, board.UpdateInput{Body: text("After"), ChangeNote: "kept"}))

	assertKept := func(t *testing.T, id, revision int64) {
		t.Helper()
		change := must(s.ItemChange(ctx, agent, id))
		got := must(s.GetItem(ctx, agent, id))
		if change.Note != "kept" || change.After.Body != "After" || change.After.Revision != revision || got.ChangeRevision != revision || !got.ChangeUnread {
			t.Fatalf("comparison changed: %+v item %+v", change, got)
		}
	}
	t.Run("note alone", func(t *testing.T) {
		got := must(s.Update(ctx, agent, check.ID, check.Revision, board.UpdateInput{ChangeNote: "only a note"}))
		if got.Revision != check.Revision {
			t.Fatalf("note alone changed the item: %+v", got)
		}
		assertKept(t, check.ID, check.Revision)
	})
	t.Run("same content", func(t *testing.T) {
		must(s.Update(ctx, agent, check.ID, check.Revision, board.UpdateInput{Body: text("After"), ChangeNote: "no-op"}))
		assertKept(t, check.ID, check.Revision)
	})
	t.Run("integration only", func(t *testing.T) {
		generation := check.StorageGeneration
		must(s.Update(ctx, admin, check.ID, check.Revision, board.UpdateInput{IntegrationOnlyUpdate: true, ExpectedGeneration: &generation,
			Fields: map[string]json.RawMessage{"evidence": json.RawMessage(`"proof"`)}}))
		assertKept(t, check.ID, check.Revision)
	})
	t.Run("force refresh", func(t *testing.T) {
		refreshed := must(s.Update(ctx, admin, check.ID, check.Revision, board.UpdateInput{ForceRefresh: true}))
		if refreshed.Revision == check.Revision {
			t.Fatal("force refresh kept the revision")
		}
		assertKept(t, check.ID, check.Revision)
	})
	t.Run("trigger readiness", func(t *testing.T) {
		ready := must(s.Update(ctx, agent, action.ID, action.Revision, board.UpdateInput{Fields: map[string]json.RawMessage{"trigger_pending": json.RawMessage("false")}}))
		if string(ready.Fields["trigger_pending"]) != "false" {
			t.Fatalf("trigger readiness: %+v", ready)
		}
		assertKept(t, action.ID, action.Revision)
	})
}

func TestLegacyItemHasNoComparison(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	now := time.Now().UTC()
	imported := must(s.ImportItems(ctx, admin, []board.ImportItem{{Item: board.Item{ID: 900, BoardID: b.ID, Kind: "fyi", KindVersion: 2,
		Subject: "Legacy", Body: "Old", State: "open", Revision: 3, CreatedAt: now, UpdatedAt: now, Author: "agent", UpdatedBy: "agent", Assignee: "agent", AuthorPrincipal: "agent", UpdatedByPrincipal: "agent"}}}))
	got := must(s.GetItem(ctx, agent, imported[0].ID))
	if got.ChangeRevision != 0 || got.ChangeUnread || got.PriorAnswer != nil {
		t.Fatalf("legacy item: %+v", got)
	}
	if _, err := s.ItemChange(ctx, agent, got.ID); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("legacy comparison: %v", err)
	}
	// The first eligible edit after upgrade records a comparison.
	edited := must(s.Update(ctx, admin, got.ID, got.Revision, board.UpdateInput{Body: text("New")}))
	if change := must(s.ItemChange(ctx, agent, got.ID)); change.Before.Body != "Old" || change.After.Revision != edited.Revision {
		t.Fatalf("legacy comparison after edit: %+v", change)
	}
}

func TestComparisonFollowsItemAccess(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.SessionMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Private", Body: "Before"}))
	must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("After")}))
	other := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "outsider", Role: board.Agent, Project: "project", Session: "other", Grants: board.GrantRead}, time.Time{}, 0)).Secret)
	_, readErr := s.GetItem(ctx, other, item.ID)
	_, changeErr := s.ItemChange(ctx, other, item.ID)
	if readErr == nil || changeErr == nil || !errors.Is(changeErr, readErr) && changeErr.Error() != readErr.Error() {
		t.Fatalf("read: %v, comparison: %v", readErr, changeErr)
	}
}

func TestReopenAnsweredDecision(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	decision := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Ship?", Body: "Original question", Fields: optionsField(changeOptions)}))
	reviewer := humanReviewer(t, s, admin, decision.BoardID)
	answer := board.Response{ActionID: "first-answer", ItemID: decision.ID, ExpectedRevision: decision.Revision, Action: "answer", Choice: "ship", Note: "Go"}
	answered := must(s.Resolve(ctx, reviewer, decision.BoardID, answer))
	if answered.Outcome != "resolved" {
		t.Fatalf("answer: %+v", answered)
	}
	closed := must(s.GetItem(ctx, agent, decision.ID))
	without := `{"options":[{"id":"wait","label":"Wait a week"},{"id":"canary","label":"Canary first"}],"recommended":"canary","reason":"new data"}`

	t.Run("editing without reopening is refused", func(t *testing.T) {
		if _, err := s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{Fields: optionsField(without)}); !errors.Is(err, board.ErrClosed) {
			t.Fatalf("closed edit: %v", err)
		}
	})
	t.Run("reopening needs a material edit", func(t *testing.T) {
		if _, err := s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, ChangeNote: "please look again"}); !errors.Is(err, board.ErrInvalid) {
			t.Fatalf("reopen without edit: %v", err)
		}
		if _, err := s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("Original question")}); !errors.Is(err, board.ErrInvalid) {
			t.Fatalf("reopen with identical content: %v", err)
		}
	})
	if got := must(s.GetItem(ctx, agent, decision.ID)); !got.Terminal || got.Revision != closed.Revision || got.Choice != "ship" || got.PriorAnswer != nil {
		t.Fatalf("refused requests changed the item: %+v", got)
	}

	reopened := must(s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Fields: optionsField(without), ChangeNote: "Shipping now is no longer possible."}))
	if reopened.ID != decision.ID || reopened.Terminal || reopened.State != "open" || reopened.Read || !reopened.AttentionUnread ||
		reopened.KindVersion != decision.KindVersion || reopened.Outcome != "" || reopened.Choice != "" || reopened.Note != "" || reopened.ResolvedBy != "" {
		t.Fatalf("reopened item: %+v", reopened)
	}
	prior := reopened.PriorAnswer
	if prior == nil || prior.ActionID != "first-answer" || prior.Revision != decision.Revision || prior.Choice != "ship" || prior.ChoiceLabel != "Ship now" ||
		prior.Note != "Go" || !prior.Stale || prior.ResolvedBy == "" {
		t.Fatalf("prior answer: %+v", prior)
	}
	change := must(s.ItemChange(ctx, agent, decision.ID))
	if !change.Reopened || change.Before.Revision != closed.Revision || change.After.Revision != reopened.Revision || change.Note != "Shipping now is no longer possible." {
		t.Fatalf("reopen comparison: %+v", change)
	}
	if counts := must(s.List(ctx, agent, decision.BoardID, board.ListFilter{})).Counts; counts.Open != 1 || counts.Unread != 1 {
		t.Fatalf("counts after reopening: %+v", counts)
	}

	// The original receipt replays without touching the reopened item.
	retry := must(s.Resolve(ctx, reviewer, decision.BoardID, answer))
	if retry.Outcome != "resolved" || retry.Receipt == nil || retry.Receipt.OriginalRevision != decision.Revision || retry.Receipt.Choice != "ship" {
		t.Fatalf("retry: %+v", retry)
	}
	if got := must(s.GetItem(ctx, agent, decision.ID)); got.Terminal || got.Revision != reopened.Revision {
		t.Fatalf("retry changed the reopened item: %+v", got)
	}

	// Acknowledging the edit keeps the stale answer.
	acked := must(s.SetRead(ctx, reviewer, decision.ID, reopened.Revision, true))
	if acked.ChangeUnread || acked.PriorAnswer == nil || !acked.PriorAnswer.Stale {
		t.Fatalf("acknowledged reopened item: %+v", acked)
	}
	// A further edit keeps the prior answer even though its option is gone.
	edited := must(s.Update(ctx, agent, decision.ID, acked.Revision, board.UpdateInput{Body: text("Revised question")}))
	if edited.PriorAnswer == nil || edited.PriorAnswer.ChoiceLabel != "Ship now" {
		t.Fatalf("prior answer lost on edit: %+v", edited)
	}

	// The old revision and the removed option are rejected; a fresh answer resolves the revised item.
	if result := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "stale-answer", ItemID: decision.ID, ExpectedRevision: decision.Revision, Action: "answer", Choice: "wait"})); result.Outcome != "conflict" {
		t.Fatalf("stale revision answer: %+v", result)
	}
	if result := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "removed-answer", ItemID: decision.ID, ExpectedRevision: edited.Revision, Action: "answer", Choice: "ship"})); result.Outcome != "invalid" {
		t.Fatalf("removed option answer: %+v", result)
	}
	fresh := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "second-answer", ItemID: decision.ID, ExpectedRevision: edited.Revision, Action: "answer", Choice: "canary"}))
	if fresh.Outcome != "resolved" || fresh.Receipt.OriginalRevision != edited.Revision || fresh.Receipt.Item.PriorAnswer != nil {
		t.Fatalf("fresh answer: %+v", fresh)
	}
	notices := must(s.Inbox(ctx, agent, decision.BoardID, 10))
	var refs []string
	for _, notice := range notices {
		for _, ref := range notice.Feedback {
			refs = append(refs, ref.ActionID)
		}
	}
	if strings.Join(refs, ",") != "first-answer,second-answer" {
		t.Fatalf("notices: %v", refs)
	}
}

func TestReopenEligibility(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	reviewer := humanReviewer(t, s, admin, b.ID)
	post := func(kind string, fields map[string]json.RawMessage) board.Item {
		return must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: kind, Subject: "Item", Body: "Before", Fields: fields}))
	}
	resolve := func(cred board.Credential, i board.Item, action, choice, note string) board.Item {
		t.Helper()
		if r := must(s.Resolve(ctx, cred, b.ID, board.Response{ActionID: "close-" + action + "-" + strings.ReplaceAll(i.Subject, " ", "-") + string(rune('a'+i.ID)), ItemID: i.ID, ExpectedRevision: i.Revision, Action: action, Choice: choice, Note: note})); r.Outcome != "resolved" {
			t.Fatalf("close %s: %+v", action, r)
		}
		return must(s.GetItem(ctx, agent, i.ID))
	}
	dismissed := resolve(agent, post("decision", optionsField(changeOptions)), "dismiss", "", "")
	fyi := resolve(reviewer, post("fyi", nil), "dismiss", "", "")
	open := post("decision", optionsField(changeOptions))
	for name, tc := range map[string]struct {
		item board.Item
		want error
	}{
		"agent-dismissed decision": {dismissed, board.ErrClosed},
		"dismissed fyi":            {fyi, board.ErrClosed},
		"open decision":            {open, board.ErrInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Update(ctx, agent, tc.item.ID, tc.item.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("Revised")})
			if !errors.Is(err, tc.want) {
				t.Fatalf("reopen: %v", err)
			}
		})
	}

	t.Run("text answer without options", func(t *testing.T) {
		plain := post("decision", nil)
		closed := resolve(reviewer, plain, "answer", "", "Use the old plan")
		reopened := must(s.Update(ctx, agent, closed.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("New facts")}))
		if reopened.Terminal || reopened.PriorAnswer == nil || reopened.PriorAnswer.Note != "Use the old plan" || reopened.PriorAnswer.ChoiceLabel != "" {
			t.Fatalf("reopened text answer: %+v", reopened)
		}
	})
	t.Run("other author without manage access", func(t *testing.T) {
		closed := resolve(reviewer, post("decision", optionsField(changeOptions)), "answer", "wait", "")
		stranger := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "stranger", Role: board.Agent, Project: "project", Session: "x", Grants: board.GrantRead | board.GrantUpdate}, time.Time{}, 0)).Secret)
		if err := s.SetMembership(ctx, admin, b.ID, "stranger", true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(ctx, stranger, closed.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("Revised")}); !errors.Is(err, board.ErrForbidden) {
			t.Fatalf("stranger reopen: %v", err)
		}
	})
	t.Run("archived board comes back", func(t *testing.T) {
		closed := resolve(reviewer, post("decision", optionsField(changeOptions)), "answer", "wait", "")
		must(s.ArchiveBoard(ctx, admin, b.ID))
		reopened := must(s.Update(ctx, agent, closed.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("Revised")}))
		if reopened.Terminal {
			t.Fatalf("not reopened: %+v", reopened)
		}
		if got := must(s.GetBoard(ctx, admin, b.ID)); got.Archived {
			t.Fatalf("reopening left the board archived: %+v", got)
		}
	})
}

func TestReopenSetupDecisionIsRefused(t *testing.T) {
	ctx := context.Background()
	s, _, _, admin := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	first := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0]
	if result := must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "setup-yes", ItemID: first.ID, ExpectedRevision: first.Revision, Action: "answer", Choice: "yes"})); result.Outcome != "resolved" {
		t.Fatalf("setup answer: %+v", result)
	}
	closed := must(s.GetItem(ctx, admin, first.ID))
	if _, err := s.Update(ctx, admin, closed.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("Revised")}); !errors.Is(err, board.ErrClosed) {
		t.Fatalf("setup reopen: %v", err)
	}
	if got := must(s.GetItem(ctx, admin, first.ID)); !got.Terminal || got.Revision != closed.Revision {
		t.Fatalf("setup decision changed: %+v", got)
	}
}

func TestReopenReturnsDeferredDecisionToQueue(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	decision := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Parked", Body: "Before", Fields: optionsField(changeOptions)}))
	reviewer := humanReviewer(t, s, admin, decision.BoardID)
	deferred := must(s.Defer(ctx, reviewer, decision.ID, decision.Revision, true))
	if r := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "deferred-answer", ItemID: decision.ID, ExpectedRevision: deferred.Revision, Action: "answer", Choice: "wait"})); r.Outcome != "resolved" {
		t.Fatalf("answer: %+v", r)
	}
	closed := must(s.GetItem(ctx, agent, decision.ID))
	reopened := must(s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("After")}))
	if reopened.DeferredAt != nil || !reopened.AttentionUnread {
		t.Fatalf("reopened deferred decision: %+v", reopened)
	}
}

func TestClosingReopenedDecisionClearsStaleAnswer(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	decision := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Close it", Body: "Before", Fields: optionsField(changeOptions)}))
	reviewer := humanReviewer(t, s, admin, decision.BoardID)
	if r := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "answer-once", ItemID: decision.ID, ExpectedRevision: decision.Revision, Action: "answer", Choice: "ship"})); r.Outcome != "resolved" {
		t.Fatalf("answer: %+v", r)
	}
	closed := must(s.GetItem(ctx, agent, decision.ID))
	reopened := must(s.Update(ctx, agent, decision.ID, closed.Revision, board.UpdateInput{ReopenAnswered: true, Body: text("After")}))
	if r := must(s.Resolve(ctx, agent, decision.BoardID, board.Response{ActionID: "agent-dismiss", ItemID: decision.ID, ExpectedRevision: reopened.Revision, Action: "dismiss"})); r.Outcome != "resolved" {
		t.Fatalf("dismiss: %+v", r)
	}
	got := must(s.GetItem(ctx, agent, decision.ID))
	if !got.Terminal || got.PriorAnswer != nil || got.ChangeUnread {
		t.Fatalf("dismissed reopened decision: %+v", got)
	}
	if change := must(s.ItemChange(ctx, agent, decision.ID)); change.Pending || change.After.Revision != reopened.Revision {
		t.Fatalf("comparison after closing: %+v", change)
	}
}

func TestImportCannotClaimAComparison(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	now := time.Now().UTC()
	base := board.Item{BoardID: b.ID, Kind: "decision", KindVersion: 2, Subject: "Imported", Body: "Old", Revision: 4, CreatedAt: now, UpdatedAt: now,
		Author: "agent", UpdatedBy: "agent", Assignee: "agent", AuthorPrincipal: "agent", UpdatedByPrincipal: "agent",
		ChangeRevision: 4, ChangeUnread: true, ChangeRedacted: true, RedactedThroughRevision: 3,
		PriorAnswer: &board.PriorAnswer{Revision: 2, Choice: "ship", Stale: true}}
	open, closed := base, base
	open.ID, open.State = 901, "open"
	closed.ID, closed.State, closed.Terminal, closed.Outcome = 902, "resolved", true, "dismiss"
	for _, item := range must(s.ImportItems(ctx, admin, []board.ImportItem{{Item: open}, {Item: closed}})) {
		got := must(s.GetItem(ctx, agent, item.ID))
		if got.ChangeRevision != 0 || got.ChangeUnread || got.ChangeRedacted || got.RedactedThroughRevision != 0 || got.Terminal && got.PriorAnswer != nil {
			t.Fatalf("imported item claims a comparison: %+v", got)
		}
		if _, err := s.ItemChange(ctx, agent, item.ID); !errors.Is(err, board.ErrNotFound) {
			t.Fatalf("imported comparison: %v", err)
		}
	}
}

func TestReopenRefusesIntegrationFlags(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	decision := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "decision", Subject: "Flags", Body: "Before", Fields: optionsField(changeOptions)}))
	reviewer := humanReviewer(t, s, admin, decision.BoardID)
	if r := must(s.Resolve(ctx, reviewer, decision.BoardID, board.Response{ActionID: "flags-answer", ItemID: decision.ID, ExpectedRevision: decision.Revision, Action: "answer", Choice: "ship"})); r.Outcome != "resolved" {
		t.Fatalf("answer: %+v", r)
	}
	closed := must(s.GetItem(ctx, agent, decision.ID))
	generation := closed.StorageGeneration
	for name, input := range map[string]board.UpdateInput{
		"force refresh":    {ReopenAnswered: true, ForceRefresh: true, Body: text("After")},
		"kind":             {ReopenAnswered: true, Kind: "decision", Body: text("After")},
		"integration only": {ReopenAnswered: true, IntegrationOnlyUpdate: true, ExpectedGeneration: &generation},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Update(ctx, admin, decision.ID, closed.Revision, input); !errors.Is(err, board.ErrInvalid) {
				t.Fatalf("reopen with %s: %v", name, err)
			}
			if got := must(s.GetItem(ctx, agent, decision.ID)); !got.Terminal || got.Revision != closed.Revision || got.Choice != "ship" {
				t.Fatalf("item changed: %+v", got)
			}
		})
	}
}

func TestKindChangesAndMigration(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	fyi := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Kind", Body: "Same"}))
	fyi = must(s.SetRead(ctx, admin, fyi.ID, fyi.Revision, true))
	rekinded := must(s.Update(ctx, admin, fyi.ID, fyi.Revision, board.UpdateInput{Kind: "decision"}))
	change := must(s.ItemChange(ctx, agent, fyi.ID))
	if change.Before.Kind != "fyi" || change.After.Kind != "decision" || rekinded.ChangeRevision != rekinded.Revision || !rekinded.ChangeUnread {
		t.Fatalf("re-kind comparison: %+v item %+v", change, rekinded)
	}

	kind := board.Kind{Key: "host/note", Label: "Note", Purpose: "Notes", Initial: "open", States: []board.State{{Key: "open"}}}
	must(s.PublishKind(ctx, admin, kind))
	b := must(s.ResolveBoard(ctx, agent, 0))
	must(s.SetBoardKinds(ctx, admin, b.ID, []string{"decision", "fyi", "host/note"}))
	note := must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "host/note", Subject: "Note", Body: "Before"}))
	edited := must(s.Update(ctx, agent, note.ID, note.Revision, board.UpdateInput{Body: text("After")}))
	newer := must(s.PublishKind(ctx, admin, kind))
	migrated := must(s.MigrateItem(ctx, admin, note.ID, edited.Revision, newer.Version, nil))
	change = must(s.ItemChange(ctx, agent, note.ID))
	if change.After.Revision != edited.Revision || migrated.ChangeRevision != edited.Revision || migrated.Revision <= edited.Revision {
		t.Fatalf("migration moved the comparison: %+v item %+v", change, migrated)
	}
}

func TestChangeNoteAcceptsWindowsLineEndings(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Note", Body: "Before"}))
	must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("After"), ChangeNote: "First line\r\nSecond line\r\n"}))
	if change := must(s.ItemChange(ctx, agent, item.ID)); change.Note != "First line\nSecond line" {
		t.Fatalf("note = %q", change.Note)
	}
}

func TestPriorAnswerWithoutReceipt(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	now := time.Now().UTC()
	imported := must(s.ImportItems(ctx, admin, []board.ImportItem{{Item: board.Item{ID: 950, BoardID: b.ID, Kind: "decision", KindVersion: 2,
		Subject: "Imported answer", Body: "Old", Fields: optionsField(changeOptions), State: "resolved", Terminal: true, Revision: 5,
		Outcome: "answer", Choice: "wait", ResolvedBy: "Reviewer", ResolvedByRole: board.Human, CreatedAt: now, UpdatedAt: now,
		Author: "agent", UpdatedBy: "agent", Assignee: "agent", AuthorPrincipal: "agent", UpdatedByPrincipal: "agent"}}}))
	reopened := must(s.Update(ctx, admin, imported[0].ID, imported[0].Revision, board.UpdateInput{ReopenAnswered: true, Body: text("New")}))
	if p := reopened.PriorAnswer; p == nil || p.Revision != 0 || p.ActionID != "" || p.ChoiceLabel != "Wait a week" {
		t.Fatalf("prior answer without receipt: %+v", p)
	}
}

func TestEditBeforeFirstReadIsNotFlagged(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	item := must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Fresh", Body: "One"}))
	unseen := must(s.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Body: text("Two"), ChangeNote: "Before anyone looked."}))
	if unseen.ChangeUnread || unseen.ChangeAfterRead || unseen.ChangeRevision != unseen.Revision {
		t.Fatalf("edit before first read: %+v", unseen)
	}
	if change := must(s.ItemChange(ctx, agent, item.ID)); change.Pending {
		t.Fatalf("unseen edit is pending: %+v", change)
	}

	read := must(s.SetRead(ctx, admin, item.ID, unseen.Revision, true))
	seen := must(s.Update(ctx, agent, item.ID, read.Revision, board.UpdateInput{Body: text("Three")}))
	if !seen.ChangeUnread || !seen.ChangeAfterRead {
		t.Fatalf("edit after read: %+v", seen)
	}
	// A second edit before the reviewer acknowledges the first is still flagged.
	again := must(s.Update(ctx, agent, item.ID, seen.Revision, board.UpdateInput{Body: text("Four")}))
	if !again.ChangeUnread || !again.ChangeAfterRead || again.ChangeRevision != again.Revision {
		t.Fatalf("second unacknowledged edit: %+v", again)
	}
}
