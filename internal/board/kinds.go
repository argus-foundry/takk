package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type FieldType string

const (
	FieldText      FieldType = "text"
	FieldBoolean   FieldType = "boolean"
	FieldTime      FieldType = "time"
	FieldEnum      FieldType = "enum"
	FieldReference FieldType = "reference"
	FieldOptions   FieldType = "options"
	FieldJSON      FieldType = "json"
)

type Field struct {
	Key             string    `json:"key"`
	Label           string    `json:"label,omitempty"`
	Type            FieldType `json:"type"`
	Required        bool      `json:"required,omitempty"`
	MaxBytes        int       `json:"max_bytes,omitempty"`
	Values          []string  `json:"values,omitempty"`
	IntegrationOnly bool      `json:"integration_only,omitempty"`
	// Hint tells an agent the exact shape of the value, with a short example.
	Hint string `json:"hint,omitempty"`
}

type State struct {
	Key      string `json:"key"`
	Terminal bool   `json:"terminal,omitempty"`
	// AwaitsAgent marks an unresolved state where a person has handed the item
	// back. Entering it records Item.SentBack. Only built-in kinds use it.
	AwaitsAgent bool `json:"awaits_agent,omitempty"`
}

type Feedback string

const (
	FeedbackSilent     Feedback = "silent"
	FeedbackComment    Feedback = "comment"
	FeedbackAnswer     Feedback = "answer"
	FeedbackTransition Feedback = "transition"
)

type Transition struct {
	Key          string   `json:"key"`
	From         string   `json:"from"`
	To           string   `json:"to"`
	Roles        []Role   `json:"roles"`
	Feedback     Feedback `json:"feedback"`
	OptionsField string   `json:"options_field,omitempty"`
	AssigneeOnly bool     `json:"assignee_only,omitempty"`
	// AgentAuthorOrAssigneeOnly limits agents to work they authored or are assigned.
	AgentAuthorOrAssigneeOnly bool `json:"agent_author_or_assignee_only,omitempty"`
	StampStart                bool `json:"stamp_start,omitempty"`
	AllowAnnotations          bool `json:"allow_annotations,omitempty"`
	RequireFeedback           bool `json:"require_feedback,omitempty"`
	// SilentRoles suppresses a notice while retaining the transition's feedback validation.
	SilentRoles []Role `json:"silent_roles,omitempty"`
}

type Kind struct {
	Key          string            `json:"key"`
	Version      int               `json:"version"`
	Label        string            `json:"label"`
	Purpose      string            `json:"purpose"`
	Initial      string            `json:"initial"`
	Fields       []Field           `json:"fields"`
	States       []State           `json:"states"`
	Transitions  []Transition      `json:"transitions"`
	UnreadOnEdit bool              `json:"unread_on_edit"`
	Quiet        bool              `json:"quiet,omitempty"`
	Presentation map[string]string `json:"presentation,omitempty"`
}

type Option struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Summary  string `json:"summary,omitempty"`
	Upside   string `json:"upside,omitempty"`
	Downside string `json:"downside,omitempty"`
}

type Options struct {
	Options              []Option `json:"options"`
	Recommended          string   `json:"recommended,omitempty"`
	Reason               string   `json:"reason,omitempty"`
	RequireAlternateNote bool     `json:"require_alternate_note,omitempty"`
}

var kindPart = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
var optionKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,39}$`)

// validOptionID reports whether id can name a decision option. "other" is the free-form answer.
func validOptionID(id string) bool {
	return optionKey.MatchString(id) && !strings.EqualFold(id, "other")
}

// ValidCustomKindKey reports whether key is a namespaced custom kind key,
// such as "host/task".
func ValidCustomKindKey(key string) bool {
	namespace, name, ok := strings.Cut(key, "/")
	return ok && kindPart.MatchString(namespace) && kindPart.MatchString(name)
}

func validKindKey(key string) bool {
	namespace, name, ok := strings.Cut(key, "/")
	if ok {
		return kindPart.MatchString(namespace) && kindPart.MatchString(name)
	}
	return key == "decision" || key == "fyi" || key == "action" || key == "todo"
}

func validKindList(keys []string) bool {
	if len(keys) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if !validKindKey(key) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func (k Kind) state(key string) (State, bool) {
	for _, state := range k.States {
		if state.Key == key {
			return state, true
		}
	}
	return State{}, false
}

func (k Kind) transition(key, from string) (Transition, bool) {
	for _, tr := range k.Transitions {
		if tr.Key == key && tr.From == from {
			return tr, true
		}
	}
	return Transition{}, false
}

func (k Kind) validate() error {
	invalid := func(reason string) error { return fmt.Errorf("%w: kind %s", ErrInvalid, reason) }
	if !validKindKey(k.Key) || !strings.Contains(k.Key, "/") || !validText(k.Label, 128, true) || !validText(k.Purpose, 4096, true) ||
		len(k.Fields) > 32 || len(k.States) > 16 || len(k.Transitions) > 64 || len(k.Presentation) > 16 {
		return invalid("definition or resource limit")
	}
	for key, value := range k.Presentation {
		if !kindPart.MatchString(key) || !validText(value, 512, false) {
			return invalid("presentation hint")
		}
	}
	fields := map[string]FieldType{}
	for _, field := range k.Fields {
		if !kindPart.MatchString(field.Key) || fields[field.Key] != "" || !validText(field.Label, 128, false) ||
			field.MaxBytes < 0 || field.MaxBytes > 65536 || field.Type != FieldText && field.Type != FieldJSON && field.MaxBytes != 0 || field.Type != FieldEnum && len(field.Values) != 0 {
			return invalid("field definition")
		}
		switch field.Type {
		case FieldText, FieldBoolean, FieldTime, FieldReference, FieldOptions, FieldJSON:
		case FieldEnum:
			if len(field.Values) == 0 || len(field.Values) > 32 {
				return invalid("enum values")
			}
			seen := map[string]bool{}
			for _, value := range field.Values {
				if !validText(value, 128, true) || seen[value] {
					return invalid("enum value")
				}
				seen[value] = true
			}
		default:
			return invalid("primitive field type")
		}
		fields[field.Key] = field.Type
	}
	states := map[string]State{}
	for _, state := range k.States {
		if !kindPart.MatchString(state.Key) || states[state.Key].Key != "" || state.AwaitsAgent {
			return invalid("state")
		}
		states[state.Key] = state
	}
	if initial, ok := states[k.Initial]; !ok || initial.Terminal {
		return invalid("initial state")
	}
	seen := map[[2]string]bool{}
	for _, tr := range k.Transitions {
		key := [2]string{tr.From, tr.Key}
		from, to := states[tr.From], states[tr.To]
		if !kindPart.MatchString(tr.Key) || seen[key] || from.Key == "" || from.Terminal || to.Key == "" || len(tr.Roles) == 0 || len(tr.Roles) > 4 {
			return invalid("transition")
		}
		seen[key] = true
		for _, role := range tr.Roles {
			if !validRole(role) {
				return invalid("transition role")
			}
		}
		if len(tr.SilentRoles) > 4 {
			return invalid("silent transition roles")
		}
		for _, role := range tr.SilentRoles {
			if !validRole(role) {
				return invalid("silent transition role")
			}
		}
		switch tr.Feedback {
		case FeedbackSilent, FeedbackTransition:
		case FeedbackComment:
			if tr.From != tr.To || tr.StampStart {
				return invalid("comment transition")
			}
		case FeedbackAnswer:
		default:
			return invalid("feedback type")
		}
		if tr.OptionsField != "" && (tr.Feedback != FeedbackAnswer || fields[tr.OptionsField] != FieldOptions) {
			return invalid("answer options field")
		}
		if tr.StampStart && to.Terminal {
			return invalid("start transition")
		}
		if (tr.AllowAnnotations || tr.RequireFeedback) && tr.Feedback != FeedbackTransition {
			return invalid("transition feedback settings")
		}
	}
	return nil
}

func presetVersion(key string) int {
	switch key {
	case "decision", "fyi":
		return 2
	case "todo":
		return 4
	case "action":
		return 2
	default:
		return 0
	}
}

func presets(key string, version int) (Kind, bool) {
	latest := presetVersion(key)
	if version == 0 {
		version = latest
	}
	if version < 1 || version > latest {
		return Kind{}, false
	}
	human := []Role{Human}
	workers := []Role{Agent, Integration, Human}
	assignedWorker := []Role{Agent, Integration}
	nonHuman := []Role{Agent, Integration, Administrator}
	comment := func(state string) Transition {
		return Transition{Key: "comment", From: state, To: state, Roles: human, Feedback: FeedbackComment}
	}
	k := Kind{Key: key, Version: version, Initial: "open", UnreadOnEdit: true, States: []State{{Key: "open"}, {Key: "resolved", Terminal: true}}, Transitions: []Transition{comment("open")}}
	switch key {
	case "decision":
		k.Label, k.Purpose = "Decision", builtinGuidance["decision"]
		k.Fields = []Field{{Key: "options", Label: "Options", Type: FieldOptions, Hint: OptionsShape}}
		k.Transitions = append(k.Transitions, Transition{Key: "answer", From: "open", To: "resolved", Roles: human, Feedback: FeedbackAnswer, OptionsField: "options"})
		if version >= 2 {
			k.Transitions = append(k.Transitions, Transition{Key: "dismiss", From: "open", To: "resolved", Roles: workers,
				Feedback: FeedbackTransition, SilentRoles: nonHuman, AgentAuthorOrAssigneeOnly: true})
		}
	case "fyi":
		k.Label, k.Purpose = "FYI", builtinGuidance["fyi"]
		dismiss := Transition{Key: "dismiss", From: "open", To: "resolved", Roles: human, Feedback: FeedbackSilent}
		if version >= 2 {
			dismiss.Roles = workers
			dismiss.Feedback = FeedbackTransition
			dismiss.SilentRoles = []Role{Human, Agent, Integration, Administrator}
		}
		k.Transitions = append(k.Transitions, dismiss,
			Transition{Key: "comment_and_dismiss", From: "open", To: "resolved", Roles: human, Feedback: FeedbackTransition, AllowAnnotations: true, RequireFeedback: true})
	case "action", "todo":
		k.Fields = []Field{{Key: "trigger", Label: "Trigger", Type: FieldText, MaxBytes: 1024}, {Key: "trigger_pending", Label: "Trigger pending", Type: FieldBoolean}}
		done := Transition{Key: "done", From: "open", To: "resolved", Roles: workers, Feedback: FeedbackTransition, AssigneeOnly: true}
		k.Transitions = append(k.Transitions, done)
		if key == "action" {
			k.Label, k.Purpose = "Action", builtinGuidance["action"]
			k.Fields = append(k.Fields, Field{Key: "blocking", Label: "Blocking", Type: FieldBoolean, Required: true}, Field{Key: "command", Label: "Command", Type: FieldText, MaxBytes: 16384})
			// Version 2 only adds to version 1; a schema migration repins open actions.
			if version >= 2 {
				k.addSendBack()
			}
		} else {
			k.Label, k.Purpose = "Todo", builtinGuidance["todo"]
			if version >= 2 {
				k.Fields = append(k.Fields, Field{Key: "command", Label: "Command", Type: FieldText, MaxBytes: 16384})
			}
			k.Quiet = true
			k.States = append(k.States, State{Key: "started"})
			done.From, done.Roles = "started", assignedWorker
			if version >= 3 {
				done.AssigneeOnly = false
				done.AgentAuthorOrAssigneeOnly = true
			}
			dropped := done
			dropped.Key = "dropped"
			k.Transitions = append(k.Transitions,
				Transition{Key: "start", From: "open", To: "started", Roles: human, Feedback: FeedbackTransition, StampStart: true},
				Transition{Key: "dropped", From: "open", To: "resolved", Roles: workers, Feedback: FeedbackTransition, AssigneeOnly: true},
				comment("started"), done, dropped)
			// Version 4 only adds to version 3; a schema migration repins open todos.
			if version >= 4 {
				k.addSendBack()
			}
		}
	default:
		return Kind{}, false
	}
	return k, true
}

// addSendBack lets a person hand an open item back to its agent. A sent-back
// item accepts what an open one does, and the agent can also dismiss it.
func (k *Kind) addSendBack() {
	human, comment := []Role{Human}, Transition{Key: "comment", From: "returned", To: "returned", Roles: []Role{Human}, Feedback: FeedbackComment}
	var again []Transition
	for i, tr := range k.Transitions {
		if tr.From != "open" || tr.Feedback == FeedbackComment {
			continue
		}
		// An annotation made as a reason must not block the other responses.
		k.Transitions[i].AllowAnnotations = true
		tr = k.Transitions[i]
		tr.From = "returned"
		again = append(again, tr)
	}
	k.States = append(k.States, State{Key: "returned", AwaitsAgent: true})
	k.Transitions = append(k.Transitions, Transition{Key: "send_back", From: "open", To: "returned", Roles: human,
		Feedback: FeedbackTransition, AllowAnnotations: true, RequireFeedback: true}, comment)
	k.Transitions = append(k.Transitions, again...)
	// Lets the agent replace a sent-back item without recording it as done.
	k.Transitions = append(k.Transitions, Transition{Key: "dismiss", From: "returned", To: "resolved", Roles: []Role{Agent, Integration},
		Feedback: FeedbackTransition, SilentRoles: []Role{Agent, Integration, Administrator}, AgentAuthorOrAssigneeOnly: true})
}

// loadKind returns the stored version, or the latest when version is zero.
// The latest built-in carries the installation's guidance.
func (s *Service) loadKind(ctx context.Context, tx *sql.Tx, key string, version int) (Kind, error) {
	if k, ok := presets(key, version); ok {
		if version == 0 {
			guidance, err := s.builtinGuidance(ctx, tx, key)
			if err != nil {
				return Kind{}, err
			}
			k.Purpose = guidance
		}
		return k, nil
	}
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT definition FROM kinds WHERE namespace=? AND key=? AND (?=0 OR version=?) ORDER BY version DESC LIMIT 1`, s.settings().Namespace, key, version, version).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Kind{}, ErrNotFound
	}
	var k Kind
	if err != nil {
		return k, err
	}
	err = json.Unmarshal([]byte(raw), &k)
	return k, err
}

func (s *Service) PublishKind(ctx context.Context, cred Credential, k Kind) (Kind, error) {
	return authorized(ctx, s, cred, GrantAuthorKind, func(tx *sql.Tx, a access) (Kind, error) {
		if a.boardID != 0 {
			return Kind{}, ErrForbidden
		}
		// The owner manages a Settings kind; a host can claim it only after
		// the owner deletes it.
		if e, err := s.catalogEntry(ctx, tx, k.Key); err == nil && e.origin == OriginSettings && !e.deleted {
			return Kind{}, fmt.Errorf("%w: kind %s is managed in Settings", ErrConflict, k.Key)
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return Kind{}, err
		}
		k, err := s.publishVersion(ctx, tx, k)
		if err != nil {
			return Kind{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO kind_settings(namespace,key,origin) VALUES(?,?,'host')
			ON CONFLICT DO UPDATE SET origin='host', deleted=0, disabled=0, guidance=NULL`, s.settings().Namespace, k.Key)
		return k, err
	})
}

// publishVersion stores k as the next immutable version of its key.
func (s *Service) publishVersion(ctx context.Context, tx *sql.Tx, k Kind) (Kind, error) {
	if err := k.validate(); err != nil {
		return Kind{}, err
	}
	var next int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM kinds WHERE namespace=? AND key=?`, s.settings().Namespace, k.Key).Scan(&next); err != nil {
		return Kind{}, err
	}
	if k.Version != 0 && k.Version != next {
		return Kind{}, ErrConflict
	}
	k.Version = next
	raw, err := json.Marshal(k)
	if err != nil {
		return Kind{}, err
	}
	if len(raw) > 65536 {
		return Kind{}, ErrInvalid
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO kinds(namespace,key,version,definition) VALUES(?,?,?,?)`, s.settings().Namespace, k.Key, k.Version, string(raw))
	return k, err
}

func (s *Service) kindCatalog(ctx context.Context, tx *sql.Tx, keys []string) ([]Kind, error) {
	kinds := make([]Kind, 0, len(keys))
	for _, key := range keys {
		k, err := s.loadKind(ctx, tx, key, 0)
		if err != nil {
			return nil, err
		}
		kinds = append(kinds, k)
	}
	return kinds, nil
}

// configuredKeys returns the board's own list or the default list.
func (s *Service) configuredKeys(ctx context.Context, tx *sql.Tx, b boardRecord) ([]string, error) {
	if !b.kinds.Valid {
		return s.defaultKeys(ctx, tx)
	}
	var keys []string
	err := json.Unmarshal([]byte(b.kinds.String), &keys)
	return keys, err
}

// enabledKeys returns the board's configured kinds that are on and not deleted.
func (s *Service) enabledKeys(ctx context.Context, tx *sql.Tx, b boardRecord) ([]string, error) {
	keys, err := s.configuredKeys(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	return s.effectiveKeys(ctx, tx, keys)
}

func (s *Service) Kinds(ctx context.Context, cred Credential, boardID int64) ([]Kind, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) ([]Kind, error) {
		b, err := s.boardFor(ctx, tx, a, boardID)
		if err != nil {
			return nil, err
		}
		keys, err := s.enabledKeys(ctx, tx, b)
		if err != nil {
			return nil, err
		}
		return s.kindCatalog(ctx, tx, keys)
	})
}

func (s *Service) ItemKind(ctx context.Context, cred Credential, itemID int64) (Kind, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Kind, error) {
		i, _, err := s.itemFor(ctx, tx, a, itemID)
		if err != nil {
			return Kind{}, err
		}
		return s.loadKind(ctx, tx, i.Kind, i.KindVersion)
	})
}

// OptionsShape is the exact value of a decision's options field, for agents.
const OptionsShape = `An object, not an array: {"options": [{"id": "ship", "label": "Ship now", "summary": "what happens", "upside": "...", "downside": "..."}, ...2 to 4 options], "recommended": "ship", "reason": "why"}. Each id is up to 40 letters, digits and hyphens, starting with a letter or digit (not "other"); label is required; recommended must be one of the ids.`

// optionsProblem says exactly what is wrong with an options value and what is expected.
func optionsProblem(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	switch {
	case strings.HasPrefix(trimmed, "["):
		return `fields.options must be an object {"options": [...], "recommended": ..., "reason": ...}, not an array: put your array under fields.options.options`
	case !strings.HasPrefix(trimmed, "{"):
		return `fields.options must be an object with an "options" array of 2 to 4 options`
	case len(raw) > 16384:
		return "fields.options is larger than 16 KB"
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(raw, &shape); err != nil {
		return "fields.options is not valid JSON"
	}
	for key := range shape {
		if !slices.Contains([]string{"options", "recommended", "reason", "require_alternate_note"}, key) {
			return fmt.Sprintf("fields.options.%s is not a property; use options, recommended, reason", key)
		}
	}
	var list []json.RawMessage
	if err := json.Unmarshal(shape["options"], &list); err != nil {
		return "fields.options.options must be an array of 2 to 4 options"
	}
	if len(list) < 2 || len(list) > 4 {
		return fmt.Sprintf("fields.options.options has %d entries; it needs 2 to 4", len(list))
	}
	textOK := func(value string, limit int, multiline bool) bool {
		return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && (!multiline || r != '\n') })
	}
	seen := map[string]bool{}
	for index, entry := range list {
		where := fmt.Sprintf("fields.options.options[%d]", index)
		var opt Option
		decoder := json.NewDecoder(strings.NewReader(string(entry)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&opt); err != nil {
			return where + ` must be an object with id, label, summary, upside, downside (string values only): ` + strings.TrimPrefix(err.Error(), "json: ")
		}
		switch {
		case opt.ID == "":
			return where + ".id is required (letters, digits and hyphens, up to 40 characters)"
		case !validOptionID(opt.ID):
			return fmt.Sprintf(`%s.id %q must be letters, digits and hyphens, start with a letter or digit, be at most 40 characters, and not be "other"`, where, opt.ID)
		case seen[opt.ID]:
			return fmt.Sprintf("%s.id %q is used twice", where, opt.ID)
		case strings.TrimSpace(opt.Label) == "":
			return where + ".label is required"
		case !textOK(opt.Label, 80, false):
			return where + ".label must be one line of at most 80 characters"
		case !textOK(opt.Summary, 400, false):
			return where + ".summary must be one line of at most 400 characters"
		case !textOK(opt.Upside, 400, false):
			return where + ".upside must be one line of at most 400 characters"
		case !textOK(opt.Downside, 400, false):
			return where + ".downside must be one line of at most 400 characters"
		}
		seen[opt.ID] = true
	}
	var recommended, reason string
	_ = json.Unmarshal(shape["recommended"], &recommended)
	_ = json.Unmarshal(shape["reason"], &reason)
	if recommended != "" && !seen[recommended] {
		return fmt.Sprintf("fields.options.recommended %q is not one of the option ids", recommended)
	}
	var alternateNote bool
	_ = json.Unmarshal(shape["require_alternate_note"], &alternateNote)
	if alternateNote && recommended == "" {
		return "fields.options.require_alternate_note needs fields.options.recommended"
	}
	if !textOK(reason, 400, true) {
		return "fields.options.reason must be at most 400 characters"
	}
	return "fields.options is not valid"
}

func parseOptions(raw json.RawMessage) (Options, error) {
	var structure Options
	if len(raw) > 16384 {
		return structure, ErrInvalid
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&structure); err != nil || !json.Valid(raw) || len(structure.Options) < 2 || len(structure.Options) > 4 {
		return structure, ErrInvalid
	}
	seen := map[string]bool{}
	textOK := func(value string, limit int, multiline bool) bool {
		return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && (!multiline || r != '\n') })
	}
	for _, opt := range structure.Options {
		if !validOptionID(opt.ID) || seen[opt.ID] || strings.TrimSpace(opt.Label) == "" ||
			!textOK(opt.Label, 80, false) || !textOK(opt.Summary, 400, false) || !textOK(opt.Upside, 400, false) || !textOK(opt.Downside, 400, false) {
			return structure, ErrInvalid
		}
		seen[opt.ID] = true
	}
	if structure.Recommended != "" && !seen[structure.Recommended] || structure.RequireAlternateNote && structure.Recommended == "" || !textOK(structure.Reason, 400, true) {
		return structure, ErrInvalid
	}
	return structure, nil
}

func fieldBool(fields map[string]json.RawMessage, key string) bool {
	var value bool
	_ = json.Unmarshal(fields[key], &value)
	return value
}

func fieldString(fields map[string]json.RawMessage, key string) string {
	var value string
	_ = json.Unmarshal(fields[key], &value)
	return value
}

// fieldExpectation says what a field's value must look like, for a rejection message.
func fieldExpectation(field Field) string {
	switch field.Type {
	case FieldBoolean:
		return "true or false (a JSON boolean, not a string)"
	case FieldText:
		max := field.MaxBytes
		if max == 0 {
			max = 4096
		}
		return fmt.Sprintf("a non-empty string of at most %d bytes", max)
	case FieldEnum:
		return "one of " + strings.Join(field.Values, ", ")
	case FieldTime:
		return "an RFC 3339 timestamp string"
	case FieldReference:
		return "the id of an item on this board"
	case FieldJSON:
		return "valid JSON"
	}
	return "a valid value"
}

// unknownFieldError names the rejected field and the fields the kind does take.
func unknownFieldError(kind Kind, key string) error {
	if len(kind.Fields) == 0 {
		return fmt.Errorf("%w: unknown field %s: kind %s takes no fields, so leave fields out", ErrInvalid, key, kind.Key)
	}
	names := make([]string, 0, len(kind.Fields))
	for _, field := range kind.Fields {
		names = append(names, field.Key)
	}
	return fmt.Errorf("%w: unknown field %s for kind %s; its fields are %s", ErrInvalid, key, kind.Key, strings.Join(names, ", "))
}

func (s *Service) validateFields(ctx context.Context, tx *sql.Tx, kind Kind, boardID int64, fields map[string]json.RawMessage) error {
	defined := map[string]bool{}
	size := 0
	for _, field := range kind.Fields {
		defined[field.Key] = true
		raw, ok := fields[field.Key]
		if !ok && !field.Required {
			continue
		}
		if !ok && field.Required {
			return fmt.Errorf("%w: fields.%s is required for kind %s: %s", ErrInvalid, field.Key, kind.Key, fieldExpectation(field))
		}
		size += len(raw)
		valid, err := s.validField(ctx, tx, boardID, field, raw)
		if err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("%w: invalid field %s: expected %s", ErrInvalid, field.Key, fieldExpectation(field))
		}
	}
	for key := range fields {
		if !defined[key] {
			return unknownFieldError(kind, key)
		}
	}
	if size > 2*65536 {
		return fmt.Errorf("%w: fields are larger than 128 KB", ErrInvalid)
	}
	if kind.Key == "action" || kind.Key == "todo" {
		trigger, command := fieldString(fields, "trigger"), fieldString(fields, "command")
		switch {
		case trigger != "" && strings.TrimSpace(trigger) == "":
			return fmt.Errorf("%w: fields.trigger must not be blank; omit it when there is no condition", ErrInvalid)
		case command != "" && strings.TrimSpace(command) == "":
			return fmt.Errorf("%w: fields.command must not be blank; omit it when there is no command", ErrInvalid)
		case fieldBool(fields, "trigger_pending") && trigger == "":
			return fmt.Errorf("%w: fields.trigger_pending is true but fields.trigger is empty; set fields.trigger to the condition being waited for", ErrInvalid)
		case fieldBool(fields, "trigger_pending") && fieldBool(fields, "blocking"):
			return fmt.Errorf("%w: fields.trigger_pending cannot be true on a blocking action, which is stuck now; set fields.blocking to false, or leave fields.trigger_pending out", ErrInvalid)
		}
	}
	return nil
}

func (s *Service) validField(ctx context.Context, tx *sql.Tx, boardID int64, field Field, raw json.RawMessage) (bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	if raw == nil || len(trimmed) > 65536 || trimmed == "null" || !utf8.Valid(raw) || !json.Valid(raw) {
		return false, nil
	}
	switch field.Type {
	case FieldJSON:
		return field.MaxBytes == 0 || len(trimmed) <= field.MaxBytes, nil
	case FieldText, FieldEnum, FieldTime:
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return false, nil
		}
		switch field.Type {
		case FieldEnum:
			return slices.Contains(field.Values, value), nil
		case FieldTime:
			_, err := time.Parse(time.RFC3339Nano, value)
			return err == nil, nil
		default:
			max := field.MaxBytes
			if max == 0 {
				max = 4096
			}
			return validText(value, max, field.Required), nil
		}
	case FieldBoolean:
		return trimmed == "true" || trimmed == "false", nil
	case FieldReference:
		var id int64
		if err := json.Unmarshal(raw, &id); err != nil || id <= 0 {
			return false, nil
		}
		var found bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=? AND board_id=?)`, id, boardID).Scan(&found)
		return found, err
	case FieldOptions:
		if _, err := parseOptions(raw); err != nil {
			return false, fmt.Errorf("%w: invalid field %s: %s. Expected %s", ErrInvalid, field.Key, optionsProblem(raw), OptionsShape)
		}
		return true, nil
	}
	return false, nil
}
