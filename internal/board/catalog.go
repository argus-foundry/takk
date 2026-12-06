package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// KindOrigin says who manages a kind in the installation catalog.
type KindOrigin string

const (
	// OriginBuiltin marks decision, fyi, action and todo.
	OriginBuiltin KindOrigin = "builtin"
	// OriginSettings marks a kind the owner created in Settings.
	OriginSettings KindOrigin = "settings"
	// OriginHost marks a kind an authorized API caller published.
	OriginHost KindOrigin = "host"
)

// BuiltinKinds lists the built-in kinds in display order.
var BuiltinKinds = []string{"decision", "fyi", "action", "todo"}

var builtinGuidance = map[string]string{
	"decision": "A choice only the human can make, and your work depends on it. Post it, then keep going on whatever the choice does not block. " +
		"Ask one question per item, give 2 to 4 options with what happens if each is chosen, and recommend one.",
	"fyi":    "Information the human should see but need not act on, such as a finding, a risk or a completed milestone.",
	"action": "A concrete step only the human can take, such as granting access, running a command on their machine or approving a purchase.",
	"todo":   "Future work you are tracking, with its trigger or readiness.",
}

// DefaultGuidance returns a built-in kind's default usage guidance.
func DefaultGuidance(key string) (string, bool) {
	guidance, ok := builtinGuidance[key]
	return guidance, ok
}

// KindSetting describes one catalog kind for the owner's Settings page.
type KindSetting struct {
	Key             string     `json:"key"`
	Label           string     `json:"label"`
	Guidance        string     `json:"guidance"`
	DefaultGuidance string     `json:"default_guidance,omitempty"`
	Customized      bool       `json:"customized,omitempty"`
	Origin          KindOrigin `json:"origin"`
	Version         int        `json:"version"`
	Enabled         bool       `json:"enabled"`
}

// KindDraft is a new Settings kind.
type KindDraft struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Guidance string `json:"guidance"`
}

type catalogEntry struct {
	key      string
	origin   KindOrigin
	disabled bool
	deleted  bool
	guidance sql.NullString
	// autoDefault puts a Settings kind in the default list without the kinds
	// setting naming it.
	autoDefault bool
}

// listedBySetting reports whether the kinds setting decides if the kind is in
// the default list.
func (e catalogEntry) listedBySetting() bool {
	return e.origin == OriginBuiltin || e.origin == OriginSettings && !e.autoDefault
}

const lastKindMessage = "At least one type must stay on."

func (s *Service) catalogEntries(ctx context.Context, tx *sql.Tx) (map[string]catalogEntry, []catalogEntry, error) {
	rows, err := tx.QueryContext(ctx, `SELECT key,origin,disabled,deleted,guidance,auto_default FROM kind_settings WHERE namespace=? ORDER BY rowid`, s.settings().Namespace)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byKey := map[string]catalogEntry{}
	var ordered []catalogEntry
	for rows.Next() {
		var e catalogEntry
		if err := rows.Scan(&e.key, &e.origin, &e.disabled, &e.deleted, &e.guidance, &e.autoDefault); err != nil {
			return nil, nil, err
		}
		byKey[e.key] = e
		ordered = append(ordered, e)
	}
	return byKey, ordered, rows.Err()
}

func (s *Service) catalogEntry(ctx context.Context, tx *sql.Tx, key string) (catalogEntry, error) {
	e := catalogEntry{key: key}
	err := tx.QueryRowContext(ctx, `SELECT origin,disabled,deleted,guidance,auto_default FROM kind_settings WHERE namespace=? AND key=?`,
		s.settings().Namespace, key).Scan(&e.origin, &e.disabled, &e.deleted, &e.guidance, &e.autoDefault)
	if errors.Is(err, sql.ErrNoRows) {
		if _, ok := builtinGuidance[key]; ok {
			return catalogEntry{key: key, origin: OriginBuiltin}, nil
		}
		return e, ErrNotFound
	}
	return e, err
}

func (s *Service) builtinGuidance(ctx context.Context, tx *sql.Tx, key string) (string, error) {
	e, err := s.catalogEntry(ctx, tx, key)
	if err != nil {
		return "", err
	}
	if e.guidance.Valid {
		return e.guidance.String, nil
	}
	return builtinGuidance[key], nil
}

// defaultKeys returns the kinds setting followed by every Settings kind.
func (s *Service) defaultKeys(ctx context.Context, tx *sql.Tx) ([]string, error) {
	keys := slices.Clone(s.settings().EnabledKinds)
	rows, err := tx.QueryContext(ctx, `SELECT key FROM kind_settings WHERE namespace=? AND origin='settings' AND auto_default=1 AND deleted=0 ORDER BY rowid`, s.settings().Namespace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys, rows.Err()
}

// effectiveKeys removes turned-off and deleted kinds.
func (s *Service) effectiveKeys(ctx context.Context, tx *sql.Tx, keys []string) ([]string, error) {
	entries, _, err := s.catalogEntries(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if e, ok := entries[key]; ok && (e.disabled || e.deleted) {
			continue
		}
		out = append(out, key)
	}
	return out, nil
}

// unavailableKind explains why a configured kind cannot take new items.
func (s *Service) unavailableKind(ctx context.Context, tx *sql.Tx, key string) error {
	e, err := s.catalogEntry(ctx, tx, key)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case e.deleted:
		return fmt.Errorf("%w: kind %s was deleted in Settings > Item types", ErrInvalid, key)
	case e.disabled:
		return fmt.Errorf("%w: kind %s is turned off in Settings > Item types; the owner can turn it on there", ErrInvalid, key)
	}
	return nil
}

// GuidanceKinds returns the latest definitions of the kinds on in the default
// list, which boards without their own list offer.
func (s *Service) GuidanceKinds(ctx context.Context) ([]Kind, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) ([]Kind, error) {
		keys, err := s.defaultKeys(ctx, tx)
		if err != nil {
			return nil, err
		}
		if keys, err = s.effectiveKeys(ctx, tx, keys); err != nil {
			return nil, err
		}
		kinds := make([]Kind, 0, len(keys))
		for _, key := range keys {
			k, err := s.loadKind(ctx, tx, key, 0)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			kinds = append(kinds, k)
		}
		return kinds, nil
	})
}

// ListedBySetting reports whether turning key on must add it to the kinds
// setting: built-ins, and Settings kinds created through that setting.
func (s *Service) ListedBySetting(ctx context.Context, key string) (bool, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (bool, error) {
		e, err := s.catalogEntry(ctx, tx, key)
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return err == nil && !e.deleted && e.listedBySetting(), err
	})
}

// DefaultKindsSetting returns the kinds setting, which starts the default list.
func (s *Service) DefaultKindsSetting() []string {
	return slices.Clone(s.settings().EnabledKinds)
}

// KindSettings lists the catalog for the owner: built-ins, then Settings
// kinds, then host kinds. Callers must authorize the owner.
func (s *Service) KindSettings(ctx context.Context) ([]KindSetting, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) ([]KindSetting, error) {
		return s.kindSettings(ctx, tx)
	})
}

func (s *Service) kindSettings(ctx context.Context, tx *sql.Tx) ([]KindSetting, error) {
	entries, ordered, err := s.catalogEntries(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []KindSetting
	for _, key := range BuiltinKinds {
		e, ok := entries[key]
		if !ok {
			e = catalogEntry{key: key, origin: OriginBuiltin}
		}
		setting, err := s.kindSetting(ctx, tx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, setting)
	}
	for _, origin := range []KindOrigin{OriginSettings, OriginHost} {
		for _, e := range ordered {
			if e.origin != origin || e.deleted {
				continue
			}
			setting, err := s.kindSetting(ctx, tx, e)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, setting)
		}
	}
	return out, nil
}

func (s *Service) kindSetting(ctx context.Context, tx *sql.Tx, e catalogEntry) (KindSetting, error) {
	k, err := s.loadKind(ctx, tx, e.key, 0)
	if err != nil {
		return KindSetting{}, err
	}
	setting := KindSetting{Key: k.Key, Label: k.Label, Guidance: k.Purpose, Origin: e.origin, Version: k.Version, Enabled: !e.disabled}
	if e.origin == OriginBuiltin {
		setting.DefaultGuidance = builtinGuidance[e.key]
		setting.Customized = e.guidance.Valid
	}
	if e.listedBySetting() {
		setting.Enabled = setting.Enabled && slices.Contains(s.settings().EnabledKinds, e.key)
	}
	return setting, nil
}

func (s *Service) kindSettingFor(ctx context.Context, tx *sql.Tx, key string) (KindSetting, error) {
	e, err := s.catalogEntry(ctx, tx, key)
	if err != nil {
		return KindSetting{}, err
	}
	return s.kindSetting(ctx, tx, e)
}

// ownerKind returns a kind the owner may change through Settings.
func (s *Service) ownerKind(ctx context.Context, tx *sql.Tx, key string) (catalogEntry, error) {
	e, err := s.catalogEntry(ctx, tx, key)
	if err != nil {
		return e, err
	}
	if e.deleted {
		return e, ErrNotFound
	}
	if e.origin == OriginHost {
		return e, fmt.Errorf("%w: type %s was added by the host app", ErrForbidden, key)
	}
	return e, nil
}

func validLabel(label string) bool {
	return validText(label, 128, true) && !strings.ContainsAny(label, "\r\n")
}

func validGuidance(guidance string) error {
	if !validText(guidance, 4096, true) {
		return fmt.Errorf("%w: guidance must be 1 to 4096 bytes", ErrInvalid)
	}
	return nil
}

// CreateSettingsKind adds a kind the owner manages. It uses the shape of the
// latest FYI preset. Callers must authorize the owner.
func (s *Service) CreateSettingsKind(ctx context.Context, draft KindDraft) (KindSetting, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (KindSetting, error) {
		key := strings.TrimSpace(draft.Key)
		label := strings.TrimSpace(draft.Label)
		if !validLabel(label) {
			return KindSetting{}, fmt.Errorf("%w: label must be one line of 1 to 128 bytes", ErrInvalid)
		}
		if !ValidCustomKindKey(key) {
			return KindSetting{}, fmt.Errorf("%w: key must be namespace/name using lowercase letters, digits, - or _, such as local/release-note", ErrInvalid)
		}
		if err := validGuidance(draft.Guidance); err != nil {
			return KindSetting{}, err
		}
		e, err := s.catalogEntry(ctx, tx, key)
		switch {
		case errors.Is(err, ErrNotFound):
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM kinds WHERE namespace=? AND key=?)`, s.settings().Namespace, key).Scan(&exists); err != nil {
				return KindSetting{}, err
			}
			if exists {
				return KindSetting{}, fmt.Errorf("%w: key %s is already used by another type", ErrInvalid, key)
			}
		case err != nil:
			return KindSetting{}, err
		case !e.deleted || e.origin != OriginSettings:
			return KindSetting{}, fmt.Errorf("%w: key %s is already used by another type", ErrInvalid, key)
		}
		k, _ := presets("fyi", 0)
		k.Key, k.Label, k.Purpose, k.Version = key, label, draft.Guidance, 0
		if _, err := s.publishVersion(ctx, tx, k); err != nil {
			return KindSetting{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO kind_settings(namespace,key,origin) VALUES(?,?,'settings')
			ON CONFLICT DO UPDATE SET origin='settings', disabled=0, deleted=0, guidance=NULL, auto_default=1`, s.settings().Namespace, key); err != nil {
			return KindSetting{}, err
		}
		return s.kindSettingFor(ctx, tx, key)
	})
}

// SetKindGuidance changes a kind's usage guidance. A Settings kind gets a new
// version; a built-in stores the installation's guidance. Callers must
// authorize the owner.
func (s *Service) SetKindGuidance(ctx context.Context, key, guidance string) (KindSetting, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (KindSetting, error) {
		e, err := s.ownerKind(ctx, tx, key)
		if err != nil {
			return KindSetting{}, err
		}
		if err := validGuidance(guidance); err != nil {
			return KindSetting{}, err
		}
		if e.origin == OriginBuiltin {
			var stored any = guidance
			if guidance == builtinGuidance[key] {
				stored = nil
			}
			if err := s.saveBuiltin(ctx, tx, key, "guidance=excluded.guidance", stored, false); err != nil {
				return KindSetting{}, err
			}
			return s.kindSettingFor(ctx, tx, key)
		}
		k, err := s.loadKind(ctx, tx, key, 0)
		if err != nil {
			return KindSetting{}, err
		}
		if k.Purpose != guidance {
			k.Purpose, k.Version = guidance, 0
			if _, err := s.publishVersion(ctx, tx, k); err != nil {
				return KindSetting{}, err
			}
		}
		return s.kindSettingFor(ctx, tx, key)
	})
}

// ResetKindGuidance restores a built-in kind's default guidance. Callers must
// authorize the owner.
func (s *Service) ResetKindGuidance(ctx context.Context, key string) (KindSetting, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (KindSetting, error) {
		e, err := s.ownerKind(ctx, tx, key)
		if err != nil {
			return KindSetting{}, err
		}
		if e.origin != OriginBuiltin {
			return KindSetting{}, fmt.Errorf("%w: only built-in types have default guidance", ErrInvalid)
		}
		if err := s.saveBuiltin(ctx, tx, key, "guidance=NULL", nil, false); err != nil {
			return KindSetting{}, err
		}
		return s.kindSettingFor(ctx, tx, key)
	})
}

func (s *Service) saveBuiltin(ctx context.Context, tx *sql.Tx, key, update string, guidance any, disabled bool) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO kind_settings(namespace,key,origin,disabled,guidance) VALUES(?,?,'builtin',?,?)
		ON CONFLICT DO UPDATE SET `+update, s.settings().Namespace, key, disabled, guidance)
	return err
}

// SetKindEnabled turns a built-in or Settings kind on or off on every board.
// Turning a built-in on does not add it to the kinds setting; the caller does
// that first. Callers must authorize the owner.
func (s *Service) SetKindEnabled(ctx context.Context, key string, enabled bool) (KindSetting, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (KindSetting, error) {
		e, err := s.ownerKind(ctx, tx, key)
		if err != nil {
			return KindSetting{}, err
		}
		if e.origin == OriginBuiltin {
			err = s.saveBuiltin(ctx, tx, key, "disabled=excluded.disabled", nil, !enabled)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE kind_settings SET disabled=? WHERE namespace=? AND key=?`, !enabled, s.settings().Namespace, key)
		}
		if err != nil {
			return KindSetting{}, err
		}
		if !enabled {
			if err := s.requireDefaultKind(ctx, tx); err != nil {
				return KindSetting{}, err
			}
		}
		return s.kindSettingFor(ctx, tx, key)
	})
}

// DeleteSettingsKind removes a Settings kind from the catalog and every
// board's own list. Its versions remain for existing items. Callers must
// authorize the owner and remove the key from the kinds setting.
func (s *Service) DeleteSettingsKind(ctx context.Context, key string) error {
	_, err := transact(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		if err := s.deletable(ctx, tx, key); err != nil {
			return struct{}{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE kind_settings SET deleted=1 WHERE namespace=? AND key=?`, s.settings().Namespace, key); err != nil {
			return struct{}{}, err
		}
		if err := s.removeFromBoardLists(ctx, tx, key); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.requireDefaultKind(ctx, tx)
	})
	return err
}

// CheckDeletable reports why the owner cannot delete key, if they cannot.
func (s *Service) CheckDeletable(ctx context.Context, key string) error {
	_, err := transact(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		return struct{}{}, s.deletable(ctx, tx, key)
	})
	return err
}

func (s *Service) deletable(ctx context.Context, tx *sql.Tx, key string) error {
	e, err := s.ownerKind(ctx, tx, key)
	if err != nil {
		return err
	}
	if e.origin == OriginBuiltin {
		return fmt.Errorf("%w: built-in types cannot be deleted; turn them off instead", ErrForbidden)
	}
	return nil
}

func (s *Service) removeFromBoardLists(ctx context.Context, tx *sql.Tx, key string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,kinds FROM boards WHERE namespace=? AND kinds IS NOT NULL`, s.settings().Namespace)
	if err != nil {
		return err
	}
	type list struct {
		id   int64
		keys []string
	}
	var changed []list
	for rows.Next() {
		var l list
		var raw string
		if err := rows.Scan(&l.id, &raw); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(raw), &l.keys); err != nil {
			rows.Close()
			return err
		}
		if slices.Contains(l.keys, key) {
			l.keys = slices.DeleteFunc(l.keys, func(k string) bool { return k == key })
			changed = append(changed, l)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, l := range changed {
		var value any
		if len(l.keys) != 0 {
			raw, err := json.Marshal(l.keys)
			if err != nil {
				return err
			}
			value = string(raw)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boards SET kinds=? WHERE id=?`, value, l.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) requireDefaultKind(ctx context.Context, tx *sql.Tx) error {
	keys, err := s.defaultKeys(ctx, tx)
	if err != nil {
		return err
	}
	if keys, err = s.effectiveKeys(ctx, tx, keys); err != nil {
		return err
	}
	for _, key := range keys {
		_, err := s.loadKind(ctx, tx, key, 0)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return fmt.Errorf("%w: %s", ErrInvalid, lastKindMessage)
}

// deletedKind reports whether key names a deleted kind.
func (s *Service) deletedKind(ctx context.Context, tx *sql.Tx, key string) (bool, error) {
	e, err := s.catalogEntry(ctx, tx, key)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return e.deleted, err
}
