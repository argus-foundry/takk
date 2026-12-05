package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

type testSettings struct{ writes int }

func (*testSettings) Read(context.Context) (SettingsView, error) {
	return SettingsView{}, nil
}

func (s *testSettings) Update(_ context.Context, changes map[string]json.RawMessage) (SettingsView, error) {
	if string(changes["setup.wake"]) != "false" {
		return SettingsView{}, board.ErrInvalid
	}
	s.writes++
	return SettingsView{}, nil
}

func TestSettingsRequiresOwnerBrowserSession(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	backend := &testSettings{}
	store := theme.Store{DataDir: t.TempDir()}
	MountSettings(f.mux, f.service, "owner", backend, config.ThemePreference{Store: store})
	page := f.call(t, "GET", "/decide", http.StatusOK, nil, nil)
	if !bytes.Contains(page.Body.Bytes(), []byte(`id="settings-link"`)) {
		t.Fatal("standalone Decide should link to settings")
	}
	const path = "/api/v1/settings"
	const origin = "http://127.0.0.1:7337"
	f.call(t, "GET", path, 401, nil, nil)
	f.call(t, "GET", path, 401, nil, bearer(f.admin))

	login := func(id string, token board.Credential) map[string]string {
		b := must(f.service.PrepareOnboarding(ctx, token))
		ticket := must(f.service.MintHumanTicket(ctx, token, id, []int64{b.ID}))
		response := f.call(t, "POST", "/api/v1/human-sessions", http.StatusCreated,
			map[string]string{"ticket": ticket}, map[string]string{"Origin": origin})
		return map[string]string{"Cookie": response.Result().Cookies()[0].String(),
			"X-CSRF-Token": decode[board.HumanSession](t, response.Body).CSRF, "Origin": origin}
	}
	visitor := login("human", board.Bearer(f.human))
	f.call(t, "GET", path, 403, nil, visitor)
	custom, err := store.Install("sample", "name = 'Sample'\nextends = 'bookish'\n", false)
	if err != nil {
		t.Fatal(err)
	}
	deletePath := path + "/themes/" + custom.ID
	f.call(t, "DELETE", deletePath, 403, nil, visitor)
	// This fixture has one setup board. Use a separate fixture for the owner.
	f = setup(t)
	MountSettings(f.mux, f.service, "owner", backend, config.ThemePreference{Store: store})
	owner := must(f.service.CreateToken(ctx, board.Principal{
		ID: "owner", Role: board.Human, Grants: board.GrantRead | board.GrantRespond,
	}, time.Time{}, 0))
	headers := login("owner", board.Bearer(owner.Secret))
	update := map[string]any{"setup.wake": false}
	f.call(t, "GET", path, 200, nil, headers)
	f.call(t, "PATCH", path, 403, update, map[string]string{"Cookie": headers["Cookie"], "Origin": origin})
	f.call(t, "PATCH", path, 403, update, map[string]string{
		"Cookie": headers["Cookie"], "Origin": "https://different.example", "X-CSRF-Token": headers["X-CSRF-Token"]})
	f.call(t, "PATCH", path, 400, map[string]bool{"setup.wake": true}, headers)
	f.call(t, "PATCH", path, 200, update, headers)
	f.call(t, "DELETE", deletePath, 403, nil, map[string]string{"Cookie": headers["Cookie"], "Origin": origin})
	f.call(t, "DELETE", deletePath, 204, nil, headers)
	f.call(t, "DELETE", deletePath, 404, nil, headers)
	if backend.writes != 1 {
		t.Fatalf("settings writes = %d", backend.writes)
	}
}

// An agent, a bare human token or an admin token must never flip the desktop
// pane setting: only an owner browser session passes the settings routes.
type recordingSettings struct{ changes []map[string]json.RawMessage }

func (*recordingSettings) Read(context.Context) (SettingsView, error) { return SettingsView{}, nil }

func (s *recordingSettings) Update(_ context.Context, changes map[string]json.RawMessage) (SettingsView, error) {
	s.changes = append(s.changes, changes)
	return SettingsView{}, nil
}

func TestDesktopPaneSettingIsOwnerBrowserOnly(t *testing.T) {
	f := setup(t)
	backend := &recordingSettings{}
	MountSettings(f.mux, f.service, "owner", backend, config.ThemePreference{Store: theme.Store{DataDir: t.TempDir()}})
	const path = "/api/v1/settings"
	on := map[string]any{"setup.desktop_pane": true}
	f.call(t, "PATCH", path, 401, on, nil)
	for name, secret := range map[string]string{"agent": f.agent, "admin": f.admin, "human": f.human} {
		req := httptest.NewRequest("PATCH", "http://127.0.0.1:7337"+path, bytes.NewReader(must(json.Marshal(on))))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("Origin", "http://127.0.0.1:7337")
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, req)
		if w.Code != 401 && w.Code != 403 {
			t.Errorf("%s token PATCH = %d, want 401 or 403", name, w.Code)
		}
	}
	if len(backend.changes) != 0 {
		t.Fatalf("a non-owner changed settings: %v", backend.changes)
	}
}
