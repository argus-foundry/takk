package board_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func kindKeys(kinds []board.Kind) []string {
	keys := make([]string, 0, len(kinds))
	for _, k := range kinds {
		keys = append(keys, k.Key)
	}
	return keys
}

func settingFor(t *testing.T, s *board.Service, key string) (board.KindSetting, bool) {
	t.Helper()
	for _, setting := range must(s.KindSettings(context.Background())) {
		if setting.Key == key {
			return setting, true
		}
	}
	return board.KindSetting{}, false
}

func TestTurnedOffKindIsHiddenAndRejected(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	team := must(s.CreateBoard(ctx, admin, "team", false))
	must(s.SetBoardKinds(ctx, admin, team.ID, []string{"todo", "fyi"}))

	if setting := must(s.SetKindEnabled(ctx, "todo", false)); setting.Enabled {
		t.Fatalf("todo still on: %+v", setting)
	}
	for _, id := range []int64{b.ID, team.ID} {
		if keys := kindKeys(must(s.Kinds(ctx, admin, id))); slices.Contains(keys, "todo") {
			t.Fatalf("board %d still offers todo: %v", id, keys)
		}
	}
	_, err := s.Post(ctx, agent, b.ID, board.PostInput{Kind: "todo", Subject: "Later"})
	if !errors.Is(err, board.ErrInvalid) || !strings.Contains(err.Error(), "turned off in Settings > Item types") {
		t.Fatalf("post of turned-off kind: %v", err)
	}
	if got := must(s.ConfiguredKinds(ctx, admin, team.ID)); !slices.Equal(got, []string{"todo", "fyi"}) {
		t.Fatalf("configured list lost the turned-off kind: %v", got)
	}

	must(s.SetKindEnabled(ctx, "todo", true))
	if keys := kindKeys(must(s.Kinds(ctx, admin, team.ID))); !slices.Equal(keys, []string{"todo", "fyi"}) {
		t.Fatalf("team kinds after turning todo on = %v", keys)
	}
	must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "todo", Subject: "Later"}))
}

func TestSettingsKindLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	team := must(s.CreateBoard(ctx, admin, "team", false))

	created := must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/release-note", Label: "Release note", Guidance: "Post one per shipped change."}))
	if created.Origin != board.OriginSettings || !created.Enabled || created.Version != 1 {
		t.Fatalf("created = %+v", created)
	}
	if keys := kindKeys(must(s.Kinds(ctx, agent, b.ID))); !slices.Contains(keys, "local/release-note") {
		t.Fatalf("default board does not offer the new kind: %v", keys)
	}
	if _, err := s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/release-note", Label: "Again", Guidance: "x"}); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("duplicate key: %v", err)
	}
	for _, draft := range []board.KindDraft{
		{Key: "release-note", Label: "Release note", Guidance: "x"},
		{Key: "local/Release", Label: "Release note", Guidance: "x"},
		{Key: "local/ok", Label: "", Guidance: "x"},
		{Key: "local/ok", Label: "Two\nlines", Guidance: "x"},
		{Key: "local/ok", Label: "OK", Guidance: "  "},
	} {
		if _, err := s.CreateSettingsKind(ctx, draft); !errors.Is(err, board.ErrInvalid) {
			t.Fatalf("draft %+v: %v", draft, err)
		}
	}

	item := must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "local/release-note", Subject: "v1 shipped"}))
	must(s.SetBoardKinds(ctx, admin, team.ID, []string{"fyi", "local/release-note"}))
	edited := must(s.SetKindGuidance(ctx, "local/release-note", "Post one per release.\nInclude the version."))
	if edited.Version != 2 || edited.Guidance != "Post one per release.\nInclude the version." {
		t.Fatalf("edited = %+v", edited)
	}
	if pinned := must(s.ItemKind(ctx, agent, item.ID)); pinned.Version != 1 || pinned.Purpose != "Post one per shipped change." {
		t.Fatalf("item kind = %+v", pinned)
	}
	if same := must(s.SetKindGuidance(ctx, "local/release-note", edited.Guidance)); same.Version != 2 {
		t.Fatalf("unchanged guidance made version %d", same.Version)
	}
	if _, err := s.ResetKindGuidance(ctx, "local/release-note"); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("reset custom: %v", err)
	}

	must(s.SetKindEnabled(ctx, "local/release-note", false))
	must(s.SetKindEnabled(ctx, "local/release-note", true))

	if err := s.DeleteSettingsKind(ctx, "local/release-note"); err != nil {
		t.Fatal(err)
	}
	if _, ok := settingFor(t, s, "local/release-note"); ok {
		t.Fatal("deleted kind still listed in Settings")
	}
	for _, id := range []int64{b.ID, team.ID} {
		if keys := kindKeys(must(s.Kinds(ctx, admin, id))); slices.Contains(keys, "local/release-note") {
			t.Fatalf("board %d still offers the deleted kind: %v", id, keys)
		}
	}
	if got := must(s.ConfiguredKinds(ctx, admin, team.ID)); !slices.Equal(got, []string{"fyi"}) {
		t.Fatalf("team list after delete = %v", got)
	}
	_, err := s.Post(ctx, agent, b.ID, board.PostInput{Kind: "local/release-note", Subject: "v2"})
	if !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("post of deleted kind: %v", err)
	}
	if _, err := s.SetBoardKinds(ctx, admin, team.ID, []string{"local/release-note"}); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("board list with deleted kind: %v", err)
	}

	// The existing item still renders and the human can close it.
	if pinned := must(s.ItemKind(ctx, agent, item.ID)); pinned.Key != "local/release-note" {
		t.Fatalf("item kind after delete = %+v", pinned)
	}
	dismiss := board.Response{ActionID: "dismiss-deleted", Action: "dismiss", ItemID: item.ID, ExpectedRevision: item.Revision}
	results := must(s.Respond(ctx, admin, b.ID, []board.Response{dismiss}))
	if results[0].Receipt == nil || !results[0].Receipt.Item.Terminal {
		t.Fatalf("closing an item of a deleted kind: %+v", results[0])
	}

	revived := must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/release-note", Label: "Release note", Guidance: "Back again."}))
	if revived.Version != 3 || !revived.Enabled {
		t.Fatalf("revived = %+v", revived)
	}
}

func TestBuiltinKindGuidance(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	defaultText, _ := board.DefaultGuidance("decision")

	setting := must(s.SetKindGuidance(ctx, "decision", "Ask only about product direction."))
	if !setting.Customized || setting.Guidance != "Ask only about product direction." || setting.DefaultGuidance != defaultText || setting.Version != 2 {
		t.Fatalf("edited built-in = %+v", setting)
	}
	kinds := must(s.Kinds(ctx, agent, b.ID))
	if kinds[0].Key != "decision" || kinds[0].Purpose != "Ask only about product direction." {
		t.Fatalf("board kinds = %+v", kinds[0])
	}
	setting = must(s.ResetKindGuidance(ctx, "decision"))
	if setting.Customized || setting.Guidance != defaultText {
		t.Fatalf("reset built-in = %+v", setting)
	}
	if err := s.DeleteSettingsKind(ctx, "decision"); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("delete built-in: %v", err)
	}
	if _, ok := settingFor(t, s, "decision"); !ok {
		t.Fatal("built-in missing after refused delete")
	}
}

func TestHostKindsAreReadOnly(t *testing.T) {
	ctx := context.Background()
	s, _, _, admin := fixture(t, board.ProjectMode)
	def := board.Kind{Key: "host/task", Label: "Task", Purpose: "Track host work.", Initial: "open",
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}}}
	must(s.PublishKind(ctx, admin, def))
	setting, ok := settingFor(t, s, "host/task")
	if !ok || setting.Origin != board.OriginHost || setting.Guidance != "Track host work." {
		t.Fatalf("host kind setting = %+v, %v", setting, ok)
	}
	if _, err := s.SetKindEnabled(ctx, "host/task", false); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("turn off host kind: %v", err)
	}
	if _, err := s.SetKindGuidance(ctx, "host/task", "Changed"); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("edit host kind: %v", err)
	}
	if err := s.DeleteSettingsKind(ctx, "host/task"); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("delete host kind: %v", err)
	}
	if _, err := s.CreateSettingsKind(ctx, board.KindDraft{Key: "host/task", Label: "Mine", Guidance: "x"}); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("claim host key: %v", err)
	}
	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/mine", Label: "Mine", Guidance: "The owner's kind."}))
	def.Key = "local/mine"
	if _, err := s.PublishKind(ctx, admin, def); !errors.Is(err, board.ErrConflict) {
		t.Fatalf("publish over a Settings kind: %v", err)
	}
	must(struct{}{}, s.DeleteSettingsKind(ctx, "local/mine"))
	must(s.PublishKind(ctx, admin, def))
	if setting, _ := settingFor(t, s, "local/mine"); setting.Origin != board.OriginHost {
		t.Fatalf("claimed after delete = %+v", setting)
	}
	if _, err := s.SetKindEnabled(ctx, "missing/kind", false); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("unknown kind: %v", err)
	}
}

func TestLastKindStaysOn(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := fixture(t, board.ProjectMode)
	for _, key := range []string{"decision", "fyi", "action"} {
		must(s.SetKindEnabled(ctx, key, false))
	}
	_, err := s.SetKindEnabled(ctx, "todo", false)
	if !errors.Is(err, board.ErrInvalid) || !strings.Contains(err.Error(), "At least one type must stay on.") {
		t.Fatalf("turn off last kind: %v", err)
	}
	if setting, _ := settingFor(t, s, "todo"); !setting.Enabled {
		t.Fatal("refused change turned todo off")
	}

	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/only", Label: "Only", Guidance: "The one kind."}))
	must(s.SetKindEnabled(ctx, "todo", false))
	if err := s.DeleteSettingsKind(ctx, "local/only"); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("delete last kind: %v", err)
	}
	if _, ok := settingFor(t, s, "local/only"); !ok {
		t.Fatal("refused delete removed the kind")
	}
}

func TestBuiltinOutsideKindsSettingShowsOff(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := fixture(t, board.ProjectMode)
	must(struct{}{}, s.SetSettings(board.Settings{Namespace: "test", EnabledKinds: []string{"decision", "fyi"}}))
	setting, _ := settingFor(t, s, "todo")
	if setting.Enabled {
		t.Fatalf("todo is outside the kinds setting but shows on: %+v", setting)
	}
	kinds := must(s.GuidanceKinds(ctx))
	if keys := kindKeys(kinds); !slices.Equal(keys, []string{"decision", "fyi"}) {
		t.Fatalf("guidance kinds = %v", keys)
	}
}

func TestSetupKindsBelongToSettings(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := fixture(t, board.ProjectMode)
	if err := s.ApplySetupSettings(ctx, nil, []string{"decision", "local/check"}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	setting, ok := settingFor(t, s, "local/check")
	if !ok || setting.Origin != board.OriginSettings {
		t.Fatalf("setup kind = %+v, %v", setting, ok)
	}
}

func TestHostClaimsDeletedKindTurnedOn(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/x", Label: "X", Guidance: "Owner text."}))
	must(s.SetKindEnabled(ctx, "local/x", false))
	must(struct{}{}, s.DeleteSettingsKind(ctx, "local/x"))
	def := board.Kind{Key: "local/x", Label: "X", Purpose: "Host text.", Initial: "open",
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}}}
	must(s.PublishKind(ctx, admin, def))
	must(s.SetBoardKinds(ctx, admin, b.ID, []string{"decision", "local/x"}))
	if keys := kindKeys(must(s.Kinds(ctx, agent, b.ID))); !slices.Contains(keys, "local/x") {
		t.Fatalf("claimed host kind is still off: %v", keys)
	}
}

func TestLastKindGuardIgnoresMissingKinds(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := fixture(t, board.ProjectMode)
	must(struct{}{}, s.SetSettings(board.Settings{Namespace: "test", EnabledKinds: []string{"decision", "acme/never-published"}}))
	if _, err := s.SetKindEnabled(ctx, "decision", false); !errors.Is(err, board.ErrInvalid) {
		t.Fatalf("turning off the only real kind: %v", err)
	}
}

func TestSetupKindsFollowTheKindsSetting(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	must(struct{}{}, s.ApplySetupSettings(ctx, nil, []string{"decision", "local/check"}, func() error { return nil }))
	listed := must(s.ListedBySetting(ctx, "local/check"))
	if !listed {
		t.Fatal("a setup kind should be listed by the kinds setting")
	}
	// The owner removed it from the kinds setting before upgrading.
	must(struct{}{}, s.SetSettings(board.Settings{Namespace: "test", EnabledKinds: []string{"decision"}}))
	if setting, _ := settingFor(t, s, "local/check"); setting.Enabled {
		t.Fatalf("removed setup kind shows on: %+v", setting)
	}
	if keys := kindKeys(must(s.Kinds(ctx, agent, b.ID))); slices.Contains(keys, "local/check") {
		t.Fatalf("removed setup kind came back: %v", keys)
	}
	if listed := must(s.ListedBySetting(ctx, "decision")); !listed {
		t.Fatal("built-ins are listed by the kinds setting")
	}
	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/new", Label: "New", Guidance: "x"}))
	if listed := must(s.ListedBySetting(ctx, "local/new")); listed {
		t.Fatal("a kind added in Settings is always in the default list")
	}
}

func TestBoardReturnsToDefaultList(t *testing.T) {
	ctx := context.Background()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	team := must(s.CreateBoard(ctx, admin, "team", false))
	if view := must(s.BoardKindSettings(ctx, admin, team.ID)); !view.FollowsDefault {
		t.Fatalf("new board does not follow the default: %+v", view)
	}

	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/old", Label: "Old", Guidance: "Old."}))
	must(s.SetBoardKinds(ctx, admin, team.ID, []string{"fyi", "todo"}))
	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/new", Label: "New", Guidance: "New."}))
	view := must(s.BoardKindSettings(ctx, admin, team.ID))
	if view.FollowsDefault || !slices.Equal(view.Kinds, []string{"fyi", "todo"}) {
		t.Fatalf("pinned board = %+v", view)
	}
	if keys := kindKeys(must(s.Kinds(ctx, admin, team.ID))); slices.Contains(keys, "local/new") {
		t.Fatalf("pinned board picked up a later kind: %v", keys)
	}

	// A kind turned off before the reset stays hidden after it.
	must(s.SetKindEnabled(ctx, "todo", false))
	kinds := must(s.ResetBoardKinds(ctx, admin, team.ID))
	keys := kindKeys(kinds)
	if slices.Contains(keys, "todo") || !slices.Contains(keys, "local/new") || !slices.Contains(keys, "local/old") {
		t.Fatalf("offered after reset = %v", keys)
	}
	view = must(s.BoardKindSettings(ctx, admin, team.ID))
	if !view.FollowsDefault || !slices.Contains(view.Kinds, "todo") {
		t.Fatalf("configured list should keep the turned-off kind: %+v", view)
	}
	if got := kindKeys(must(s.Kinds(ctx, admin, team.ID))); !slices.Equal(got, keys) {
		t.Fatalf("discovery = %v, reset reported %v", got, keys)
	}

	// Following the default, the board gains and loses Settings kinds.
	must(s.CreateSettingsKind(ctx, board.KindDraft{Key: "local/later", Label: "Later", Guidance: "Later."}))
	if got := kindKeys(must(s.Kinds(ctx, admin, team.ID))); !slices.Contains(got, "local/later") {
		t.Fatalf("followed board missed a new kind: %v", got)
	}
	if err := s.DeleteSettingsKind(ctx, "local/old"); err != nil {
		t.Fatal(err)
	}
	if got := kindKeys(must(s.Kinds(ctx, admin, team.ID))); slices.Contains(got, "local/old") {
		t.Fatalf("followed board kept a deleted kind: %v", got)
	}

	// Resetting again is harmless; a board agent may not reset its own list.
	must(s.ResetBoardKinds(ctx, admin, team.ID))
	if _, err := s.ResetBoardKinds(ctx, agent, team.ID); err == nil {
		t.Fatal("agent reset a board list")
	}
}
