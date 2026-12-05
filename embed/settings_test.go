package embed_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/argus-foundry/takk/client"
	"github.com/argus-foundry/takk/embed"
)

type hostSettings struct {
	mu      sync.Mutex
	port    int
	pending bool
	updates []map[string]json.RawMessage
}

func (h *hostSettings) ReadSettings(context.Context) (embed.HostSettingsView, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return embed.HostSettingsView{
		Fields: []embed.SettingField{{Key: "host.port", Label: "Board port", Type: "integer",
			Default: 7743, Value: h.port, RequiresRestart: true, RestartPending: h.pending}},
		RestartMessage: "Restart the host to apply the board port.",
	}, nil
}

func (h *hostSettings) UpdateSettings(_ context.Context, changes map[string]json.RawMessage) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updates = append(h.updates, changes)
	var port int
	if err := json.Unmarshal(changes["host.port"], &port); err != nil || port < 1024 {
		return fmt.Errorf("%w: board port must be at least 1024", embed.ErrInvalid)
	}
	h.port, h.pending = port, true
	return nil
}

type settingsHarness struct {
	server  *embed.Server
	http    *httptest.Server
	admin   *client.Client
	browser *client.Client
	human   string
}

func openSettings(t *testing.T, options embed.Options) settingsHarness {
	t.Helper()
	ctx := t.Context()
	server := parityValue(embed.New(ctx, options))
	t.Cleanup(func() { _ = server.Close() })
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	auth := parityValue(server.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Reviewer",
		AdministratorToken: savedToken(t, options.DataDir)}))
	writeToken(t, options.DataDir, auth.AdministratorToken)
	admin := parityValue(client.New(httpServer.URL, auth.AdministratorToken, httpServer.Client()))
	return settingsHarness{server: server, http: httpServer, admin: admin, human: auth.HumanID}
}

func savedToken(t *testing.T, dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "test-token"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func writeToken(t *testing.T, dir, token string) {
	if err := os.WriteFile(filepath.Join(dir, "test-token"), []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
}

// login exchanges a review ticket for the owner's browser session.
func (h *settingsHarness) login(t *testing.T) *client.Client {
	t.Helper()
	ctx := t.Context()
	b := parityValue(h.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Review", ExternalKey: fmt.Sprintf("review-%d", len(h.http.URL))}))
	if err := h.admin.SetMembership(ctx, b.ID, h.human, true); err != nil {
		t.Fatal(err)
	}
	ticket := parityValue(h.admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: h.human, BoardIDs: []int64{b.ID}}))
	jar := parityValue(cookiejar.New(nil))
	httpClient := h.http.Client()
	httpClient.Jar = jar
	browser := parityValue(client.New(h.http.URL, "", httpClient))
	session := parityValue(browser.ExchangeHumanTicket(ctx, ticket.Ticket))
	return browser.WithCSRF(session.CSRF)
}

func (h *settingsHarness) get(t *testing.T, path string) (int, string) {
	t.Helper()
	res, err := h.http.Client().Get(h.http.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(body)
}

func fieldKeys(view client.SettingsView) []string {
	var keys []string
	for _, field := range view.Fields {
		keys = append(keys, field.Key)
	}
	return keys
}

func changes(t *testing.T, values map[string]any) client.SettingsChanges {
	out := client.SettingsChanges{}
	for key, value := range values {
		out[key] = parityValue(json.Marshal(value))
	}
	return out
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var apiErr *client.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
		t.Fatalf("error = %v, want HTTP %d", err, status)
	}
}

func TestEmbeddedSettingsPage(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	host := &hostSettings{port: 7743}
	options := embed.Options{DataDir: dir, Settings: embed.Settings{AllowOverride: true},
		SettingsPage: &embed.SettingsPage{Owner: "human", Host: host}}
	h := openSettings(t, options)

	status, page := h.get(t, "/decide")
	if status != http.StatusOK || !strings.Contains(page, `id="settings-link"`) {
		t.Fatalf("Decide did not link to Settings: %d", status)
	}
	status, page = h.get(t, "/settings")
	if status != http.StatusOK || !strings.Contains(page, `src="/settings/settings.js"`) || !strings.Contains(page, `href="/settings/settings.css"`) {
		t.Fatalf("Settings page: %d", status)
	}
	for _, asset := range []string{"/settings/settings.js", "/settings/settings.css", "/decide/transport.js", "/decide/themes.css"} {
		if status, _ := h.get(t, asset); status != http.StatusOK {
			t.Fatalf("GET %s = %d", asset, status)
		}
	}
	if status, _ := h.get(t, "/api/v1/settings"); status != http.StatusUnauthorized {
		t.Fatalf("anonymous settings read = %d", status)
	}
	if _, err := h.admin.GetServerSettings(ctx); err == nil {
		t.Fatal("administrator token read settings without a browser session")
	}

	owner := h.login(t)
	view := parityValue(owner.GetServerSettings(ctx))
	want := []string{"theme", "display_name", "board.mode", "board.name", "board.allow_override", "kinds", "event_retention", "host.port"}
	if keys := fieldKeys(view); !slices.Equal(keys, want) {
		t.Fatalf("fields = %v, want %v", keys, want)
	}
	if view.Fields[len(view.Fields)-1].Group != "Host" || view.RestartMessage != "" {
		t.Fatalf("host field view: %+v", view)
	}

	if _, err := owner.WithCSRF("").UpdateServerSettings(ctx, changes(t, map[string]any{"theme": "ink"})); err == nil {
		t.Fatal("settings write accepted without a CSRF token")
	}
	// Valid standalone values must still be rejected when embedded.
	hidden := map[string]any{"port": 7400, "keep_running": true, "setup.address": "domain", "setup.wake": false,
		"board.namespace": "other", "host.unknown": 1}
	for key, value := range hidden {
		_, err := owner.UpdateServerSettings(ctx, changes(t, map[string]any{key: value, "theme": "ink"}))
		wantStatus(t, err, http.StatusBadRequest)
	}
	_, err := owner.UpdateServerSettings(ctx, changes(t, map[string]any{"host.port": 80, "theme": "ink"}))
	wantStatus(t, err, http.StatusBadRequest)
	if !strings.Contains(err.Error(), "at least 1024") || h.server.Theme() != "prism" {
		t.Fatalf("host rejection: %v, theme %q", err, h.server.Theme())
	}
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("rejected writes created the configuration file")
	}

	view = parityValue(owner.UpdateServerSettings(ctx, changes(t, map[string]any{
		"theme": "ink", "kinds": []string{"decision", "fyi"}, "host.port": 7800})))
	if got := host.updates[len(host.updates)-1]; len(got) != 1 || string(got["host.port"]) != "7800" {
		t.Fatalf("host received %v", got)
	}
	if h.server.Theme() != "ink" || view.RestartMessage != "Restart the host to apply the board port." {
		t.Fatalf("after save: theme %q, restart %q", h.server.Theme(), view.RestartMessage)
	}
	live := parityValue(h.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Live", ExternalKey: "live"}))
	if kinds := parityValue(h.admin.GetBoardSettings(ctx, live.ID)).Kinds; !slices.Equal(kinds, []string{"decision", "fyi"}) {
		t.Fatalf("live kinds = %v", kinds)
	}
	status, page = h.get(t, "/settings")
	if status != http.StatusOK || !strings.Contains(page, `data-theme="ink"`) {
		t.Fatal("Settings page did not render the saved theme")
	}

	h.http.Close()
	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	options.Settings.EnabledKinds = []string{"todo"}
	reopened := openSettings(t, options)
	restarted := parityValue(reopened.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Restarted", ExternalKey: "restarted"}))
	if kinds := parityValue(reopened.admin.GetBoardSettings(ctx, restarted.ID)).Kinds; !slices.Equal(kinds, []string{"decision", "fyi"}) {
		t.Fatalf("saved kinds after restart = %v", kinds)
	}
}

func TestEmbeddedSettingsPageWithoutHostFields(t *testing.T) {
	ctx := t.Context()
	h := openSettings(t, embed.Options{DataDir: t.TempDir(), SettingsPage: &embed.SettingsPage{Owner: "human"}})
	owner := h.login(t)
	view := parityValue(owner.GetServerSettings(ctx))
	if keys := fieldKeys(view); slices.Contains(keys, "host.port") || len(keys) != 7 {
		t.Fatalf("fields = %v", keys)
	}
	_, err := owner.UpdateServerSettings(ctx, changes(t, map[string]any{"host.port": 7800}))
	wantStatus(t, err, http.StatusBadRequest)
	if _, err := embed.New(ctx, embed.Options{DataDir: t.TempDir(), SettingsPage: &embed.SettingsPage{}}); err == nil {
		t.Fatal("accepted a Settings page without an owner")
	}
}

func TestEmbeddedSettingsBehindTrustedProxy(t *testing.T) {
	ctx := t.Context()
	proxy := httptest.NewUnstartedServer(nil)
	t.Cleanup(proxy.Close)
	origin := "https://" + proxy.Listener.Addr().String()
	server := parityValue(embed.New(ctx, embed.Options{DataDir: t.TempDir(), TrustedOrigins: []string{origin},
		TrustForwardedHeaders: true, SettingsPage: &embed.SettingsPage{Owner: "human"}}))
	t.Cleanup(func() { _ = server.Close() })
	auth := parityValue(server.Bootstrap(ctx, embed.BootstrapOptions{AdministratorID: "host", HumanID: "human", HumanName: "Reviewer"}))
	upstream := httptest.NewServer(server)
	t.Cleanup(upstream.Close)
	target := parityValue(url.Parse(upstream.URL))
	proxy.Config.Handler = &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.SetXForwarded()
	}}
	proxy.StartTLS()
	admin := parityValue(client.New(upstream.URL, auth.AdministratorToken, upstream.Client()))
	b := parityValue(admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Review", ExternalKey: "review"}))
	if err := admin.SetMembership(ctx, b.ID, auth.HumanID, true); err != nil {
		t.Fatal(err)
	}
	ticket := parityValue(admin.CreateHumanTicket(ctx, client.HumanTicketRequest{PrincipalID: auth.HumanID, BoardIDs: []int64{b.ID}}))
	httpClient := proxy.Client()
	httpClient.Jar = parityValue(cookiejar.New(nil))
	browser := parityValue(client.New(origin, "", httpClient))
	session := parityValue(browser.ExchangeHumanTicket(ctx, ticket.Ticket))
	owner := browser.WithCSRF(session.CSRF)
	parityValue(owner.UpdateServerSettings(ctx, changes(t, map[string]any{"theme": "terminal"})))
	if server.Theme() != "terminal" {
		t.Fatalf("theme through proxy = %q", server.Theme())
	}
	res := parityValue(httpClient.Get(origin + "/settings"))
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("Settings through proxy = %d", res.StatusCode)
	}
}

func TestEmbeddedSettingsKeepsSavedDisplayName(t *testing.T) {
	ctx := t.Context()
	options := embed.Options{DataDir: t.TempDir(), SettingsPage: &embed.SettingsPage{Owner: "human"}}
	h := openSettings(t, options)
	owner := h.login(t)
	name := func(view client.SettingsView) any {
		for _, field := range view.Fields {
			if field.Key == "display_name" {
				return field.Value
			}
		}
		return nil
	}
	if got := name(parityValue(owner.GetServerSettings(ctx))); got != "Reviewer" {
		t.Fatalf("initial display name = %v", got)
	}
	for _, bad := range []any{"  ", strings.Repeat("x", 257), 7} {
		_, err := owner.UpdateServerSettings(ctx, changes(t, map[string]any{"display_name": bad, "theme": "ink"}))
		wantStatus(t, err, http.StatusBadRequest)
	}
	if h.server.Theme() != "prism" {
		t.Fatal("an invalid display name saved other settings")
	}
	if got := name(parityValue(owner.UpdateServerSettings(ctx, changes(t, map[string]any{"display_name": "Aaron N."})))); got != "Aaron N." {
		t.Fatalf("saved display name = %v", got)
	}
	session := parityValue(owner.CurrentHumanSession(ctx))
	if session.DisplayName != "Aaron N." {
		t.Fatalf("live display name = %q", session.DisplayName)
	}

	// The host bootstraps with its own name on every start.
	h.http.Close()
	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openSettings(t, options)
	session = parityValue(reopened.login(t).CurrentHumanSession(ctx))
	if session.DisplayName != "Aaron N." {
		t.Fatalf("display name after restart = %q", session.DisplayName)
	}

	reopened.http.Close()
	if err := reopened.server.Close(); err != nil {
		t.Fatal(err)
	}
	// Without the Settings page, the host's name applies as before.
	options.SettingsPage = nil
	plain := openSettings(t, options)
	session = parityValue(plain.login(t).CurrentHumanSession(ctx))
	if session.DisplayName != "Reviewer" {
		t.Fatalf("display name without Settings = %q", session.DisplayName)
	}
}

func TestEmbeddedSettingsManagesKinds(t *testing.T) {
	ctx := t.Context()
	options := embed.Options{DataDir: t.TempDir(), SettingsPage: &embed.SettingsPage{Owner: "human"}}
	options.Settings.EnabledKinds = []string{"decision", "host/task"}
	h := openSettings(t, options)
	parityValue(h.admin.PublishKind(ctx, client.Kind{Key: "host/task", Label: "Task", Purpose: "Track host work.", Initial: "open",
		States:      []client.State{{Key: "open"}, {Key: "done", Terminal: true}},
		Transitions: []client.Transition{{Key: "done", From: "open", To: "done", Roles: []client.Role{client.Human}, Feedback: client.FeedbackTransition}}}))
	owner := h.login(t)
	enabled := map[string]bool{}
	origins := map[string]client.KindOrigin{}
	for _, setting := range parityValue(owner.ListKindSettings(ctx)).Kinds {
		enabled[setting.Key], origins[setting.Key] = setting.Enabled, setting.Origin
	}
	if !enabled["decision"] || enabled["todo"] || origins["host/task"] != client.KindOrigin("host") {
		t.Fatalf("embedded kinds: enabled %v, origins %v", enabled, origins)
	}

	on := true
	if todo := parityValue(owner.UpdateKindSetting(ctx, "todo", client.KindChange{Enabled: &on})); !todo.Enabled {
		t.Fatalf("todo = %+v", todo)
	}
	off := false
	_, err := owner.UpdateKindSetting(ctx, "host/task", client.KindChange{Enabled: &off})
	wantStatus(t, err, http.StatusForbidden)
	parityValue(owner.CreateKindSetting(ctx, client.KindDraft{Key: "local/check", Label: "Check", Guidance: "Ask for a release check."}))

	live := parityValue(h.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Live", ExternalKey: "live"}))
	want := []string{"decision", "host/task", "todo", "local/check"}
	if kinds := parityValue(h.admin.GetBoardSettings(ctx, live.ID)).Kinds; !slices.Equal(kinds, want) {
		t.Fatalf("live kinds = %v, want %v", kinds, want)
	}
	if err := owner.DeleteKindSetting(ctx, "local/check"); err != nil {
		t.Fatal(err)
	}
	err = owner.DeleteKindSetting(ctx, "decision")
	wantStatus(t, err, http.StatusForbidden)

	h.http.Close()
	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openSettings(t, options)
	restarted := parityValue(reopened.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Restarted", ExternalKey: "restarted"}))
	if kinds := parityValue(reopened.admin.GetBoardSettings(ctx, restarted.ID)).Kinds; !slices.Equal(kinds, want[:3]) {
		t.Fatalf("kinds after restart = %v", kinds)
	}
}

func TestClientReturnsBoardToDefaultKinds(t *testing.T) {
	ctx := t.Context()
	h := openSettings(t, embed.Options{DataDir: t.TempDir(), SettingsPage: &embed.SettingsPage{Owner: "human"}})
	owner := h.login(t)
	team := parityValue(h.admin.CreateBoard(ctx, client.CreateBoardRequest{Name: "Team", ExternalKey: "team"}))
	parityValue(h.admin.SetBoardSettings(ctx, team.ID, client.BoardSettings{Kinds: []string{"fyi"}}))
	if view := parityValue(h.admin.GetBoardSettings(ctx, team.ID)); view.FollowsDefault || !slices.Equal(view.Kinds, []string{"fyi"}) {
		t.Fatalf("pinned = %+v", view)
	}
	added := parityValue(owner.CreateKindSetting(ctx, client.KindDraft{Key: "local/release-note", Label: "Release note", Guidance: "One per release."}))
	offered := func() []string {
		var keys []string
		for _, kind := range parityValue(h.admin.ListKinds(ctx, team.ID)).Kinds {
			keys = append(keys, kind.Key)
		}
		return keys
	}
	if slices.Contains(offered(), added.Key) {
		t.Fatal("pinned board offered a kind added later")
	}

	reset := parityValue(h.admin.ResetBoardKinds(ctx, team.ID))
	if !reset.FollowsDefault || !slices.Contains(reset.Kinds, added.Key) {
		t.Fatalf("reset = %+v", reset)
	}
	if !slices.Contains(offered(), added.Key) {
		t.Fatal("reset board does not offer the added kind")
	}
	if err := owner.DeleteKindSetting(ctx, added.Key); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(offered(), added.Key) {
		t.Fatal("reset board still offers the deleted kind")
	}
	if view := parityValue(h.admin.GetBoardSettings(ctx, team.ID)); !view.FollowsDefault {
		t.Fatalf("after delete = %+v", view)
	}

	// SetBoardSettings pins again, whatever FollowsDefault says.
	parityValue(h.admin.SetBoardSettings(ctx, team.ID, client.BoardSettings{Kinds: []string{"todo"}, FollowsDefault: true}))
	if view := parityValue(h.admin.GetBoardSettings(ctx, team.ID)); view.FollowsDefault || !slices.Equal(view.Kinds, []string{"todo"}) {
		t.Fatalf("re-pinned = %+v", view)
	}
}
