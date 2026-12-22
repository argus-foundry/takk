package api

import (
	"context"
	"encoding/json"
	"fmt"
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
	mountPageAssets(mux, appearance, TaskBoards{}, "",
		pageAsset{"/settings", "static/settings.html", "text/html; charset=utf-8"},
		pageAsset{"/settings/settings.js", "static/settings.js", "text/javascript; charset=utf-8"},
		pageAsset{"/settings/settings-kinds.js", "static/settings-kinds.js", "text/javascript; charset=utf-8"},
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
	kinds := kindSettings{service: service, backend: backend}
	mux.HandleFunc("GET "+prefix+"/settings/kinds", ownerOnly(kinds.list))
	mux.HandleFunc("POST "+prefix+"/settings/kinds", ownerOnly(kinds.create))
	mux.HandleFunc("PATCH "+prefix+"/settings/kinds/{key...}", ownerOnly(kinds.change))
	mux.HandleFunc("DELETE "+prefix+"/settings/kinds/{key...}", ownerOnly(kinds.remove))
}

// kindSettings serves the Settings page's Kinds section. The kinds setting
// starts the default list, so it changes through the settings backend.
type kindSettings struct {
	service *board.Service
	backend SettingsBackend
}

// KindSettingList is the Settings kinds listing.
type KindSettingList struct {
	Kinds []board.KindSetting `json:"kinds"`
}

func (k kindSettings) list(w http.ResponseWriter, r *http.Request) {
	kinds, err := k.service.KindSettings(r.Context())
	reply(w, http.StatusOK, KindSettingList{kinds}, err)
}

func (k kindSettings) create(w http.ResponseWriter, r *http.Request) {
	var draft board.KindDraft
	if !readJSON(w, r, &draft) {
		return
	}
	setting, err := k.service.CreateSettingsKind(r.Context(), draft)
	reply(w, http.StatusCreated, setting, err)
}

// KindChange changes one Settings kind. Set exactly one field.
type KindChange struct {
	Guidance      *string `json:"guidance,omitempty"`
	ResetGuidance bool    `json:"reset_guidance,omitempty"`
	Enabled       *bool   `json:"enabled,omitempty"`
}

func (k kindSettings) change(w http.ResponseWriter, r *http.Request) {
	var change KindChange
	if !readJSON(w, r, &change) {
		return
	}
	key := r.PathValue("key")
	ctx := r.Context()
	var setting board.KindSetting
	var err error
	switch {
	case change.Guidance != nil && !change.ResetGuidance && change.Enabled == nil:
		setting, err = k.service.SetKindGuidance(ctx, key, *change.Guidance)
	case change.ResetGuidance && change.Guidance == nil && change.Enabled == nil:
		setting, err = k.service.ResetKindGuidance(ctx, key)
	case change.Enabled != nil && change.Guidance == nil && !change.ResetGuidance:
		if *change.Enabled {
			err = k.addToDefaultList(ctx, key)
		}
		if err == nil {
			setting, err = k.service.SetKindEnabled(ctx, key, *change.Enabled)
		}
	default:
		err = fmt.Errorf("%w: change one of guidance, reset_guidance or enabled", board.ErrInvalid)
	}
	reply(w, http.StatusOK, setting, err)
}

// addToDefaultList adds a kind the kinds setting omits, so turning it on
// offers it on boards that use the default list. It writes the setting
// before the database so a failure leaves the kind off.
func (k kindSettings) addToDefaultList(ctx context.Context, key string) error {
	listed, err := k.service.ListedBySetting(ctx, key)
	if err != nil || !listed {
		return err
	}
	current := k.service.DefaultKindsSetting()
	if slices.Contains(current, key) {
		return nil
	}
	return k.saveDefaultList(ctx, append(current, key))
}

func (k kindSettings) saveDefaultList(ctx context.Context, keys []string) error {
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	_, err = k.backend.Update(ctx, map[string]json.RawMessage{"kinds": raw})
	return err
}

func (k kindSettings) remove(w http.ResponseWriter, r *http.Request) {
	// The kinds setting changes first: if the delete then fails, a Settings
	// kind stays in the default list through the catalog.
	key := r.PathValue("key")
	err := k.service.CheckDeletable(r.Context(), key)
	if current := k.service.DefaultKindsSetting(); err == nil && slices.Contains(current, key) {
		err = k.saveDefaultList(r.Context(), slices.DeleteFunc(current, func(k string) bool { return k == key }))
	}
	if err == nil {
		err = k.service.DeleteSettingsKind(r.Context(), key)
	}
	reply(w, http.StatusNoContent, nil, err)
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
