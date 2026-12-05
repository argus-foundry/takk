package embed_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

func TestTaskProjectionThroughClientAndRestart(t *testing.T) {
	ctx := t.Context()
	options := embed.Options{DataDir: t.TempDir()}
	server := parityValue(embed.New(ctx, options))
	t.Cleanup(func() { _ = server.Close() })
	auth := parityValue(server.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Reviewer"}))
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	admin := parityValue(client.New(httpServer.URL, auth.AdministratorToken, httpServer.Client()))
	team := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Team", ExternalKey: "team"}))
	other := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Other", ExternalKey: "other"}))
	kind := parityValue(admin.PublishKind(ctx, client.Kind{
		Key: "host/task", Label: "Task", Purpose: "Track authored work", Initial: "open",
		Fields: []client.Field{
			{Key: "state", Type: client.FieldText, Required: true, IntegrationOnly: true},
			{Key: "blocker", Type: client.FieldText, IntegrationOnly: true},
			{Key: "allow_no_ci", Type: client.FieldBoolean, IntegrationOnly: true},
			{Key: "evidence", Type: client.FieldJSON, IntegrationOnly: true},
		},
		States: []client.State{{Key: "open"}, {Key: "done", Terminal: true}, {Key: "dropped", Terminal: true}},
		Transitions: []client.Transition{
			{Key: "done", From: "open", To: "done", Roles: []client.Role{client.Integration, client.Agent, client.Human},
				Feedback: client.FeedbackTransition, SilentRoles: []client.Role{client.Integration, client.Agent, client.Administrator}},
			{Key: "dropped", From: "open", To: "dropped", Roles: []client.Role{client.Integration, client.Agent, client.Human},
				Feedback: client.FeedbackTransition, RequireFeedback: true, SilentRoles: []client.Role{client.Integration, client.Agent, client.Administrator}},
		},
	}))
	parityValue(admin.SetBoardSettings(ctx, team.ID, client.BoardSettings{Kinds: []string{"fyi", kind.Key}}))
	for _, def := range parityValue(admin.ListKinds(ctx, other.ID)).Kinds {
		if def.Key == kind.Key {
			t.Fatal("enabling a kind on the team board changed the other board")
		}
	}
	fields := map[string]json.RawMessage{
		"state": json.RawMessage(`"blocked"`), "blocker": json.RawMessage(`"CI"`), "allow_no_ci": json.RawMessage("true"),
	}
	post := func(subject string) client.Item {
		initial := parityValue(admin.PostItem(ctx, team.ID, client.PostInput{Kind: "fyi", Subject: subject}))
		return parityValue(admin.UpdateItem(ctx, initial.ID, client.UpdateItemRequest{ExpectedRevision: initial.Revision,
			UpdateInput: client.UpdateInput{Kind: kind.Key, Fields: fields}}))
	}
	item := post("Release")
	observed := parityValue(admin.UpdateItem(ctx, item.ID, client.UpdateItemRequest{ExpectedRevision: item.Revision,
		UpdateInput: client.UpdateInput{IntegrationOnlyUpdate: true, ExpectedGeneration: &item.StorageGeneration,
			Fields: map[string]json.RawMessage{"evidence": json.RawMessage(`{"merged":true}`)}}}))
	if observed.Revision != item.Revision || !observed.UpdatedAt.Equal(item.UpdatedAt) || observed.StorageGeneration != item.StorageGeneration+1 {
		t.Fatalf("evidence changed the authored version: %+v", observed)
	}
	normal := client.UpdateItemRequest{ExpectedRevision: item.Revision, UpdateInput: client.UpdateInput{
		ExpectedGeneration: &item.StorageGeneration, Fields: map[string]json.RawMessage{"evidence": json.RawMessage(`{"merged":false}`)},
	}}
	if _, err := admin.UpdateItem(ctx, item.ID, normal); err == nil {
		t.Fatal("normal edit overwrote a newer evidence observation")
	}
	closeAction := client.Response{
		ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "release-done", Action: "done",
		ExpectedGeneration: &item.StorageGeneration,
		Fields: map[string]json.RawMessage{
			"state": json.RawMessage(`"done"`), "blocker": json.RawMessage("null"), "allow_no_ci": json.RawMessage("false"),
		},
	}
	stale := parityValue(admin.Respond(ctx, team.ID, []client.Response{closeAction})).Results[0]
	if stale.Outcome != "conflict" || stale.Item == nil || stale.Item.StorageGeneration != observed.StorageGeneration {
		t.Fatalf("close using superseded evidence: %+v", stale)
	}
	closeAction.ExpectedGeneration = &observed.StorageGeneration
	closed := parityValue(admin.Respond(ctx, team.ID, []client.Response{closeAction})).Results[0]
	if closed.Outcome != "resolved" || closed.Receipt == nil || !closed.Receipt.OriginalUpdatedAt.Equal(item.UpdatedAt) {
		t.Fatalf("close drafted before evidence: %+v", closed)
	}
	finished := closed.Receipt.Item
	if !finished.Terminal || finished.StorageGeneration != observed.StorageGeneration+1 ||
		string(finished.Fields["state"]) != `"done"` || finished.Fields["blocker"] != nil ||
		string(finished.Fields["allow_no_ci"]) != "false" || string(finished.Fields["evidence"]) != `{"merged":true}` {
		t.Fatalf("closed task projection: %+v", finished)
	}
	drop := post("Obsolete")
	normal.ExpectedRevision = drop.Revision
	normal.ExpectedGeneration = &drop.StorageGeneration
	edited := parityValue(admin.UpdateItem(ctx, drop.ID, normal))
	if edited.StorageGeneration != drop.StorageGeneration+1 || edited.Revision != drop.Revision+1 {
		t.Fatalf("normal edit did not advance both versions: %+v", edited)
	}
	drop = edited
	droppedAction := client.Response{ItemID: drop.ID, ExpectedRevision: drop.Revision, ActionID: "drop", Action: "dropped",
		Fields: map[string]json.RawMessage{"allow_no_ci": json.RawMessage("false")}}
	if rejected := parityValue(admin.Respond(ctx, team.ID, []client.Response{droppedAction})).Results[0]; rejected.Outcome != "invalid" {
		t.Fatalf("drop without note = %+v", rejected)
	}
	unmodified := parityValue(admin.GetItem(ctx, drop.ID))
	if unmodified.Terminal || string(unmodified.Fields["allow_no_ci"]) != "true" {
		t.Fatalf("rejected drop partially applied: %+v", unmodified)
	}
	droppedAction.Note = "Obsolete"
	dropped := parityValue(admin.Respond(ctx, team.ID, []client.Response{droppedAction})).Results[0]
	if dropped.Outcome != "resolved" || string(dropped.Receipt.Item.Fields["allow_no_ci"]) != "false" {
		t.Fatalf("drop with note = %+v", dropped)
	}
	if inbox := parityValue(admin.Inbox(ctx, client.InboxQuery{})); len(inbox.Notices) != 0 {
		t.Fatalf("task close produced notices: %+v", inbox)
	}
	history := finished
	history.ID, history.ResolvedBy, history.ResolvedByRole = 900, "Source coordinator", client.Agent
	parityValue(admin.ImportItems(ctx, []client.ImportItem{{Item: history}}))
	httpServer.Close()
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := parityValue(embed.New(ctx, options))
	t.Cleanup(func() { _ = reopened.Close() })
	reopenedHTTP := httptest.NewServer(reopened)
	t.Cleanup(reopenedHTTP.Close)
	restartedAdmin := parityValue(client.New(reopenedHTTP.URL, auth.AdministratorToken, reopenedHTTP.Client()))
	for _, want := range []client.Item{finished, history} {
		got := parityValue(restartedAdmin.GetItem(ctx, want.ID))
		if !got.Terminal || !reflect.DeepEqual(got.Fields, want.Fields) || got.ResolvedByRole != want.ResolvedByRole || got.ResolvedBy != want.ResolvedBy {
			t.Fatalf("task %d after restart: %+v", want.ID, got)
		}
	}
}

func parityValue[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
