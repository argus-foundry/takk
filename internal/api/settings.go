package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/theme"
)

type SettingsView struct {
	Fields            []config.SettingField `json:"fields"`
	RestartCommand    string                `json:"restart_command,omitempty"`
	RestartMessage    string                `json:"restart_message,omitempty"`
	DomainPending     bool                  `json:"domain_pending,omitempty"`
	DomainOrigin      string                `json:"domain_origin,omitempty"`
	ServiceTransition bool                  `json:"service_transition,omitempty"`
	ServiceError      string                `json:"service_error,omitempty"`
	CustomThemes      []theme.Custom        `json:"custom_themes,omitempty"`
}

type SettingsBackend interface {
	Read(context.Context) (SettingsView, error)
	Update(context.Context, map[string]json.RawMessage) (SettingsView, error)
}

func MountSettings(mux *http.ServeMux, service *board.Service, owner string, backend SettingsBackend, appearance config.ThemePreference) {
	s := server{service}
	mountPageAssets(mux, appearance, TaskBoards{},
		pageAsset{"/settings", "static/settings.html", "text/html; charset=utf-8"},
		pageAsset{"/settings/settings.js", "static/settings.js", "text/javascript; charset=utf-8"},
		pageAsset{"/settings/settings.css", "static/settings.css", "text/css; charset=utf-8"},
	)
	ownerOnly := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			noStore(w)
			_, session, err := s.browserSession(r)
			if err == nil {
				err = s.checkBrowserRequest(r, session)
			}
			if err == nil && (session.PrincipalID != owner || !session.CanRespond) {
				err = board.ErrForbidden
			}
			if err != nil {
				fail(w, err)
				return
			}
			next(w, r)
		}
	}
	handle := ownerOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			var updates map[string]json.RawMessage
			if !readJSON(w, r, &updates) {
				return
			}
			view, err := backend.Update(r.Context(), updates)
			reply(w, http.StatusOK, withThemes(view, appearance.Store), err)
			return
		}
		view, err := backend.Read(r.Context())
		reply(w, http.StatusOK, withThemes(view, appearance.Store), err)
	})
	mux.HandleFunc("GET "+prefix+"/settings", handle)
	mux.HandleFunc("PATCH "+prefix+"/settings", handle)
	mux.HandleFunc("DELETE "+prefix+"/settings/themes/{theme}", ownerOnly(func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusNoContent, nil, themeError(appearance.Store.Delete(r.PathValue("theme"))))
	}))
}

func withThemes(view SettingsView, store theme.Store) SettingsView {
	for i, field := range view.Fields {
		if field.Key != "theme" {
			continue
		}
		view.CustomThemes = store.List()
		field.Options = config.ThemeChoices(view.CustomThemes)
		if !slices.ContainsFunc(field.Options, func(o config.SettingOption) bool { return o.Value == field.Value }) {
			field.Value = field.Default
		}
		view.Fields[i] = field
		break
	}
	return view
}
