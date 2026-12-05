package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

// kindsBackend applies the kinds setting to the service, as both real
// settings backends do.
type kindsBackend struct {
	service *board.Service
	saved   [][]string
}

func (*kindsBackend) Read(context.Context) (SettingsView, error) { return SettingsView{}, nil }

func (b *kindsBackend) Update(_ context.Context, changes map[string]json.RawMessage) (SettingsView, error) {
	var kinds []string
	if len(changes) != 1 || json.Unmarshal(changes["kinds"], &kinds) != nil {
		return SettingsView{}, board.ErrInvalid
	}
	b.saved = append(b.saved, kinds)
	return SettingsView{}, b.service.SetSettings(board.Settings{Namespace: "test", Mode: board.ProjectMode, AllowOverride: true, EnabledKinds: kinds})
}

func TestKindSettingsAPI(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	backend := &kindsBackend{service: f.service}
	MountSettings(f.mux, f.service, "owner", backend, config.ThemePreference{Store: theme.Store{DataDir: t.TempDir()}})
	const origin = "http://127.0.0.1:7337"
	login := func(id string, token board.Credential) map[string]string {
		b := must(f.service.PrepareOnboarding(ctx, token))
		ticket := must(f.service.MintHumanTicket(ctx, token, id, []int64{b.ID}))
		response := f.call(t, "POST", "/api/v1/human-sessions", http.StatusCreated,
			map[string]string{"ticket": ticket}, map[string]string{"Origin": origin})
		return map[string]string{"Cookie": response.Result().Cookies()[0].String(),
			"X-CSRF-Token": decode[board.HumanSession](t, response.Body).CSRF, "Origin": origin}
	}
	owner := must(f.service.CreateToken(ctx, board.Principal{ID: "owner", Role: board.Human, Grants: board.GrantRead | board.GrantRespond}, time.Time{}, 0))
	headers := login("owner", board.Bearer(owner.Secret))
	noCSRF := map[string]string{"Cookie": headers["Cookie"], "Origin": origin}
	const path = "/api/v1/settings/kinds"

	// Only the owner's browser session may read or write, with CSRF on writes.
	f.call(t, "GET", path, 401, nil, nil)
	f.call(t, "GET", path, 401, nil, bearer(f.admin))
	draft := map[string]string{"label": "Release note", "key": "local/release-note", "guidance": "Post one per shipped change."}
	f.call(t, "POST", path, 403, draft, noCSRF)

	list := decode[KindSettingList](t, f.call(t, "GET", path, 200, nil, headers).Body).Kinds
	if len(list) != 4 || list[0].Key != "decision" || list[0].Origin != board.OriginBuiltin || !list[0].Enabled {
		t.Fatalf("initial kinds = %+v", list)
	}

	created := decode[board.KindSetting](t, f.call(t, "POST", path, 201, draft, headers).Body)
	if created.Origin != board.OriginSettings || created.Version != 1 {
		t.Fatalf("created = %+v", created)
	}
	invalid := f.call(t, "POST", path, 400, map[string]string{"label": "Bad", "key": "bad", "guidance": "x"}, headers)
	if !strings.Contains(invalid.Body.String(), "namespace/name") {
		t.Fatalf("invalid key message: %s", invalid.Body.String())
	}

	edited := decode[board.KindSetting](t, f.call(t, "PATCH", path+"/local/release-note", 200,
		map[string]string{"guidance": "Post one per release."}, headers).Body)
	if edited.Version != 2 || edited.Guidance != "Post one per release." {
		t.Fatalf("edited = %+v", edited)
	}
	f.call(t, "PATCH", path+"/local/release-note", 400, map[string]any{"guidance": "x", "enabled": false}, headers)
	f.call(t, "PATCH", path+"/local/release-note", 403, map[string]bool{"enabled": false}, noCSRF)
	off := decode[board.KindSetting](t, f.call(t, "PATCH", path+"/local/release-note", 200, map[string]bool{"enabled": false}, headers).Body)
	if off.Enabled {
		t.Fatalf("still on: %+v", off)
	}

	// A built-in outside the kinds setting is added to it when turned on.
	must(struct{}{}, f.service.SetSettings(board.Settings{Namespace: "test", Mode: board.ProjectMode, AllowOverride: true, EnabledKinds: []string{"decision", "fyi"}}))
	todo := decode[board.KindSetting](t, f.call(t, "PATCH", path+"/todo", 200, map[string]bool{"enabled": true}, headers).Body)
	if !todo.Enabled || len(backend.saved) != 1 || !slices.Equal(backend.saved[0], []string{"decision", "fyi", "todo"}) {
		t.Fatalf("todo = %+v, saved %v", todo, backend.saved)
	}
	f.call(t, "PATCH", path+"/decision", 200, map[string]string{"guidance": "Ask about direction only."}, headers)
	reset := decode[board.KindSetting](t, f.call(t, "PATCH", path+"/decision", 200, map[string]bool{"reset_guidance": true}, headers).Body)
	if reset.Customized {
		t.Fatalf("reset = %+v", reset)
	}
	f.call(t, "DELETE", path+"/decision", 403, nil, headers)

	kind := board.Kind{Key: "host/task", Label: "Task", Purpose: "Track host work.", Initial: "open",
		States:      []board.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []board.Transition{{Key: "done", From: "open", To: "done", Roles: []board.Role{board.Human}, Feedback: board.FeedbackTransition}}}
	must(f.service.PublishKind(ctx, board.Bearer(f.admin), kind))
	f.call(t, "PATCH", path+"/host/task", 403, map[string]bool{"enabled": false}, headers)
	// A refused delete leaves the kinds setting alone, even when it names the kind.
	must(struct{}{}, f.service.SetSettings(board.Settings{Namespace: "test", Mode: board.ProjectMode, AllowOverride: true, EnabledKinds: []string{"decision", "fyi", "todo", "host/task"}}))
	saved := len(backend.saved)
	f.call(t, "DELETE", path+"/host/task", 403, nil, headers)
	if len(backend.saved) != saved {
		t.Fatalf("refused delete wrote the kinds setting: %v", backend.saved)
	}

	f.call(t, "DELETE", path+"/local/release-note", 403, nil, noCSRF)
	f.call(t, "DELETE", path+"/local/release-note", 204, nil, headers)
	f.call(t, "DELETE", path+"/local/release-note", 404, nil, headers)
	list = decode[KindSettingList](t, f.call(t, "GET", path, 200, nil, headers).Body).Kinds
	var keys []string
	for _, setting := range list {
		keys = append(keys, setting.Key)
	}
	if !slices.Equal(keys, []string{"decision", "fyi", "action", "todo", "host/task"}) {
		t.Fatalf("kinds after delete = %v", keys)
	}
}
