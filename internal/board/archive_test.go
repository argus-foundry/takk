package board_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/store"
)

func reviewerToken(t *testing.T, s *board.Service, id string) board.Credential {
	t.Helper()
	return board.Bearer(must(s.CreateToken(t.Context(), board.Principal{ID: id, Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0)).Secret)
}

func boardEvents(t *testing.T, s *board.Service, cred board.Credential, id int64) []string {
	t.Helper()
	var out []string
	for _, e := range must(s.BoardEvents(t.Context(), cred, id)) {
		out = append(out, e.Operation+":"+e.Reason+":"+e.PrincipalID)
	}
	return out
}

func TestArchiveKeepsAccessAndPostUnarchives(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	b := must(s.ResolveBoard(ctx, agent, 0))
	if err := s.SetMembership(ctx, admin, b.ID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	open := must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "fyi", Subject: "Kept"}))

	archived := must(s.ArchiveBoard(ctx, human, b.ID))
	if !archived.Archived || archived.ArchivedAt == nil {
		t.Fatalf("archive = %+v", archived)
	}
	again := must(s.ArchiveBoard(ctx, human, b.ID))
	if !again.ArchivedAt.Equal(*archived.ArchivedAt) {
		t.Fatal("archiving an archived board changed it")
	}
	// Every access path keeps working: agent listing marks it, items stay answerable.
	listed := must(s.ListBoards(ctx, agent, 0, 0))
	if len(listed) != 1 || !listed[0].Archived {
		t.Fatalf("agent listing = %+v", listed)
	}
	if got := must(s.GetBoard(ctx, human, b.ID)); !got.Archived {
		t.Fatalf("human read = %+v", got)
	}
	result := must(s.Resolve(ctx, human, b.ID, board.Response{ActionID: "read", ItemID: open.ID, ExpectedRevision: open.Revision, Action: "dismiss"}))
	if result.Outcome != "resolved" {
		t.Fatalf("answer on archived board: %+v", result)
	}
	if got := must(s.GetBoard(ctx, agent, b.ID)); !got.Archived {
		t.Fatal("a response unarchived the board")
	}

	must(s.Post(ctx, agent, b.ID, board.PostInput{Kind: "fyi", Subject: "Back"}))
	if got := must(s.GetBoard(ctx, agent, b.ID)); got.Archived || got.ArchivedAt != nil {
		t.Fatalf("post did not unarchive: %+v", got)
	}
	want := []string{"archived:owner:reviewer", "unarchived:post:agent"}
	if got := boardEvents(t, s, admin, b.ID); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("board events = %v", got)
	}
}

func TestUnarchiveBoard(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	must(s.ArchiveBoard(ctx, admin, b.ID))
	restored := must(s.UnarchiveBoard(ctx, agent, b.ID))
	if restored.Archived {
		t.Fatalf("unarchive = %+v", restored)
	}
	must(s.UnarchiveBoard(ctx, agent, b.ID))
	if got := boardEvents(t, s, admin, b.ID); len(got) != 2 || got[1] != "unarchived:request:agent" {
		t.Fatalf("an active board recorded another event: %v", got)
	}
	stranger := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "stranger", Role: board.Agent, Project: "elsewhere", Session: "other", Grants: board.GrantRead}, time.Time{}, 0)).Secret)
	if _, err := s.UnarchiveBoard(ctx, stranger, b.ID); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("unarchive without access: %v", err)
	}
}

func TestOnlyHumansAndAdministratorsArchive(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	b := must(s.ResolveBoard(ctx, agent, 0))
	integration := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "host", Role: board.Integration, Grants: board.GrantRead | board.GrantRespond | board.GrantManageBoard}, time.Time{}, 0)).Secret)
	reader := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "reader", Role: board.Human, Grants: board.GrantRead}, time.Time{}, 0)).Secret)
	if err := s.SetMembership(ctx, admin, b.ID, "reader", true); err != nil {
		t.Fatal(err)
	}
	for name, cred := range map[string]board.Credential{"agent": agent, "integration": integration, "read-only human": reader} {
		if _, err := s.ArchiveBoard(ctx, cred, b.ID); !errors.Is(err, board.ErrForbidden) {
			t.Fatalf("%s archived: %v", name, err)
		}
	}
	if got := must(s.GetBoard(ctx, admin, b.ID)); got.Archived {
		t.Fatal("a refused archive changed the board")
	}
}

func TestHostBoardsNeedOptIn(t *testing.T) {
	ctx := t.Context()
	s, _, _, admin := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	integration := board.Bearer(must(s.CreateToken(ctx, board.Principal{ID: "host", Role: board.Integration, Grants: board.GrantRead | board.GrantCreateBoard | board.GrantManageBoard}, time.Time{}, 0)).Secret)
	hosted := must(s.CreateBoardByKey(ctx, integration, "Hosted", false, "host:7"))
	if err := s.SetMembership(ctx, admin, hosted.ID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveBoard(ctx, human, hosted.ID); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("host board archived without opt-in: %v", err)
	}
	if _, err := s.ArchiveBoard(ctx, admin, hosted.ID); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("administrator archived a host board without opt-in: %v", err)
	}
	s.AllowArchivingHostBoards(true)
	if got := must(s.ArchiveBoard(ctx, human, hosted.ID)); !got.Archived {
		t.Fatalf("opted-in archive = %+v", got)
	}
	if got := must(s.UnarchiveBoard(ctx, integration, hosted.ID)); got.Archived {
		t.Fatal("host could not restore its board")
	}
}

func TestBrowserSessionArchivesAndReportsHostOption(t *testing.T) {
	ctx := t.Context()
	s, _, agent, admin := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	b := must(s.ResolveBoard(ctx, agent, 0))
	if err := s.SetMembership(ctx, admin, b.ID, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	ticket := must(s.MintHumanTicket(ctx, human, "", []int64{b.ID}))
	secret, session, err := s.ExchangeHumanTicket(ctx, ticket, "")
	if err != nil {
		t.Fatal(err)
	}
	if session.ArchiveHostBoards {
		t.Fatal("session reports host archiving without the option")
	}
	browser := board.BrowserSession(secret)
	if got := must(s.ArchiveBoard(ctx, browser, b.ID)); !got.Archived {
		t.Fatalf("browser archive = %+v", got)
	}
	if got := must(s.UnarchiveBoard(ctx, browser, b.ID)); got.Archived {
		t.Fatalf("browser restore = %+v", got)
	}
	s.AllowArchivingHostBoards(true)
	if !must(s.HumanSession(ctx, browser)).ArchiveHostBoards {
		t.Fatal("session does not report the host option")
	}
}

func TestGettingStartedArchivesWhenFinished(t *testing.T) {
	ctx := t.Context()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	preferences := config.Defaults("").OnboardingPreferences(false)
	respond := func(item board.Item, action, choice string) {
		t.Helper()
		result := must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: action + choice, ItemID: item.ID, ExpectedRevision: item.Revision, Action: action, Choice: choice}))
		if result.Outcome != "resolved" {
			t.Fatalf("%s %s: %+v", action, choice, result)
		}
	}
	for _, choice := range []string{"yes", "localhost", "project", "allow", "wait", "browser"} {
		respond(must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0], "answer", choice)
		must(s.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error {
			preferences = p
			return nil
		}))
		if must(s.GetBoard(ctx, human, setup.ID)).Archived {
			t.Fatalf("archived before the walkthrough finished (after %s)", choice)
		}
	}
	openAction := func() []board.Item {
		var open []board.Item
		for _, item := range must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "action"})).Items {
			if !item.Terminal {
				open = append(open, item)
			}
		}
		return open
	}
	if cards := openAction(); len(cards) != 1 || !strings.HasPrefix(cards[0].Subject, "Open Settings and try a different theme") {
		t.Fatalf("theme card = %+v", cards)
	}
	advance := func(theme string) {
		t.Helper()
		preferences.Theme = theme
		must(s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }))
	}
	starting := preferences.Theme // recorded when the card was posted
	advance(starting)
	advance(starting)
	if cards := openAction(); len(cards) != 1 || !strings.HasPrefix(cards[0].Subject, "Open Settings") {
		t.Fatalf("first-post card appeared with the theme unchanged: %+v", cards)
	}
	advance("sparse")
	if cards := openAction(); len(cards) != 1 || !strings.HasPrefix(cards[0].Subject, "Open Claude") {
		t.Fatalf("first-post card = %+v", cards)
	}
	if fyis := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "fyi"})).Items; len(fyis) != 0 {
		t.Fatalf("completion card appeared before the first post: %+v", fyis)
	}
	must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "First real post"}))
	done := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "fyi"})).Items
	if len(done) != 1 || done[0].Subject != "You're set up" {
		t.Fatalf("completion card = %+v", done)
	}
	respond(done[0], "dismiss", "")
	if got := must(s.GetBoard(ctx, human, setup.ID)); !got.Archived {
		t.Fatal("Getting started stayed in the rail after the walkthrough finished")
	}
	if got := boardEvents(t, s, human, setup.ID); len(got) != 1 || got[0] != "archived:onboarding_complete:reviewer" {
		t.Fatalf("board events = %v", got)
	}
}

func TestDemoBoardIsArchivable(t *testing.T) {
	ctx := context.Background()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	demo, _, err := s.PrepareDemo(ctx, agent, human)
	if err != nil {
		t.Fatal(err)
	}
	if got := must(s.ArchiveBoard(ctx, human, demo.ID)); !got.Archived {
		t.Fatalf("demo archive = %+v", got)
	}
}

func TestThemeCardMarkedDoneStillCompletesWalkthrough(t *testing.T) {
	ctx := t.Context()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	preferences := config.Defaults("").OnboardingPreferences(false)
	for _, choice := range []string{"yes", "localhost", "choose", "wait", "browser"} {
		item := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0]
		must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "a" + choice, ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Choice: choice}))
		must(s.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error { preferences = p; return nil }))
	}
	if preferences.Mode != board.ProjectMode || !preferences.AllowOverride {
		t.Fatalf("Allow agents to choose saved mode %q, override %v", preferences.Mode, preferences.AllowOverride)
	}
	var theme board.Item
	for _, item := range must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "action"})).Items {
		if !item.Terminal {
			theme = item
		}
	}
	if !strings.HasPrefix(theme.Subject, "Open Settings and try a different theme") {
		t.Fatalf("open action = %+v", theme)
	}
	if r := must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "theme-done", ItemID: theme.ID, ExpectedRevision: theme.Revision, Action: "done"})); r.Outcome != "resolved" {
		t.Fatalf("mark done: %+v", r)
	}
	must(s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }))
	if done := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "fyi"})).Items; len(done) != 0 {
		t.Fatalf("completion card appeared before the first post: %+v", done)
	}
	must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "First real post"}))
	if done := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "fyi"})).Items; len(done) != 1 || done[0].Subject != "You're set up" {
		t.Fatalf("completion card = %+v", done)
	}
}

func TestFirstPostBeforeThemeCardClosesSkipsFirstPostCard(t *testing.T) {
	ctx := t.Context()
	s, _, agent, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	preferences := config.Defaults("").OnboardingPreferences(false)
	for _, choice := range []string{"yes", "localhost", "project", "allow", "wait", "browser"} {
		item := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0]
		must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "a" + choice, ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Choice: choice}))
		must(s.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error { preferences = p; return nil }))
	}
	must(s.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Early post"}))
	preferences.Theme = "sparse"
	must(s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }))
	if done := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "fyi"})).Items; len(done) != 1 || done[0].Subject != "You're set up" {
		t.Fatalf("completion card = %+v", done)
	}
	for _, item := range must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "action"})).Items {
		if !item.Terminal {
			t.Fatalf("open action left behind: %+v", item)
		}
	}
}

func TestThemeSavedBeforeNextPassClosesThemeCard(t *testing.T) {
	ctx := t.Context()
	s, _, _, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	preferences := config.Defaults("").OnboardingPreferences(false)
	for _, choice := range []string{"yes", "localhost", "project", "allow", "wait", "browser"} {
		item := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0]
		must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "a" + choice, ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Choice: choice}))
		must(s.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error { preferences = p; return nil }))
	}
	// The theme changes before any further pass has looked at the new card.
	preferences.Theme = "sparse"
	must(s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }))
	var open []string
	for _, item := range must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "action"})).Items {
		if !item.Terminal {
			open = append(open, item.Subject)
		}
	}
	if len(open) != 1 || open[0] != "Open Claude and ask it to add something to your board." {
		t.Fatalf("open actions = %q", open)
	}
}

// A theme card posted by an earlier release can have no starting theme recorded.
func TestThemeCardWithoutBaselineRecordsItOnFirstPass(t *testing.T) {
	ctx := t.Context()
	s, path, _, _ := fixture(t, board.ProjectMode)
	human := reviewerToken(t, s, "reviewer")
	setup := must(s.PrepareOnboarding(ctx, human))
	preferences := config.Defaults("").OnboardingPreferences(false)
	for _, choice := range []string{"yes", "localhost", "project", "allow", "wait", "browser"} {
		item := must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "decision"})).Items[0]
		must(s.Resolve(ctx, human, setup.ID, board.Response{ActionID: "a" + choice, ItemID: item.ID, ExpectedRevision: item.Revision, Action: "answer", Choice: choice}))
		must(s.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error { preferences = p; return nil }))
	}
	db := must(store.Open(ctx, path))
	defer db.Close()
	must(db.ExecContext(ctx, `UPDATE onboarding SET theme_baseline=NULL`))
	openAfter := func(theme string) string {
		t.Helper()
		preferences.Theme = theme
		must(s.AdvanceOnboarding(ctx, preferences, func(board.SetupPreferences) error { return nil }))
		for _, item := range must(s.List(ctx, human, setup.ID, board.ListFilter{Kind: "action"})).Items {
			if !item.Terminal {
				return item.Subject
			}
		}
		return ""
	}
	for range 2 {
		if got := openAfter("sparse"); !strings.HasPrefix(got, "Open Settings") {
			t.Fatalf("open action with the theme unchanged = %q", got)
		}
	}
	if got := openAfter("prism"); !strings.HasPrefix(got, "Open Claude") {
		t.Fatalf("open action after a theme change = %q", got)
	}
}
