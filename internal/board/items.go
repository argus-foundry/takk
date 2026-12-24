package board

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

func pageLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	return min(limit, 200)
}

func readItem(ctx context.Context, tx *sql.Tx, boardID, itemID int64) (Item, error) {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT payload FROM items WHERE id=? AND board_id=?`, itemID, boardID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	return decodeItem(raw)
}

func decodeItem(raw string) (Item, error) {
	var i Item
	err := json.Unmarshal([]byte(raw), &i)
	return i, err
}

func (s *Service) itemFor(ctx context.Context, tx *sql.Tx, a access, itemID int64) (Item, boardRecord, error) {
	var id int64
	args := append([]any{itemID}, s.boardArgs(a)...)
	err := tx.QueryRowContext(ctx, `SELECT b.id FROM items i JOIN boards b ON b.id=i.board_id WHERE i.id=?`+boardAccess, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, boardRecord{}, ErrNotFound
	}
	if err != nil {
		return Item{}, boardRecord{}, err
	}
	b, err := s.boardFor(ctx, tx, a, id)
	if err != nil {
		return Item{}, b, err
	}
	i, err := readItem(ctx, tx, b.ID, itemID)
	return i, b, err
}

func (s *Service) GetItem(ctx context.Context, cred Credential, itemID int64) (Item, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Item, error) {
		i, _, err := s.itemFor(ctx, tx, a, itemID)
		return i, err
	})
}

func setAttention(i *Item, k Kind) {
	i.AttentionUnread = !i.Terminal && i.SentBack == nil && !i.Read && i.DeferredAt == nil && !k.Quiet &&
		!((i.Kind == "action" || i.Kind == "todo") && fieldBool(i.Fields, "trigger_pending"))
}

func validItemContent(subject, body string) bool {
	return itemContentProblem(subject, body) == ""
}

// itemContentProblem says which of subject and body is wrong and what is expected, or "" when both are fine.
func itemContentProblem(subject, body string) string {
	switch {
	case strings.TrimSpace(subject) == "":
		return "subject is required: one line of text, at most 240 bytes"
	case !validText(subject, 240, true) || strings.ContainsFunc(subject, unicode.IsControl):
		return "subject must be one line of valid text (no newlines or control characters), at most 240 bytes; put detail in body"
	case !validText(body, 64*1024, false):
		return "body must be valid text of at most 65536 bytes"
	}
	return ""
}

func (s *Service) Post(ctx context.Context, cred Credential, boardID int64, input PostInput) (Item, error) {
	return authorized(ctx, s, cred, GrantPost, func(tx *sql.Tx, a access) (Item, error) {
		b, err := s.resolveBoard(ctx, tx, a, boardID)
		if err != nil {
			return Item{}, err
		}
		item, err := s.postOnBoard(ctx, tx, a, b, input)
		if err != nil {
			return item, err
		}
		return item, s.completeSetupTrial(ctx, tx, b, a)
	})
}

func (s *Service) postOnBoard(ctx context.Context, tx *sql.Tx, a access, b boardRecord, input PostInput) (Item, error) {
	if !validKindKey(input.Kind) {
		return Item{}, fmt.Errorf("%w: kind %q is not a valid kind key; use board_kinds to list the kinds", ErrInvalid, input.Kind)
	}
	if problem := itemContentProblem(input.Subject, input.Body); problem != "" {
		return Item{}, fmt.Errorf("%w: %s", ErrInvalid, problem)
	}
	k, err := s.enabledKind(ctx, tx, b, input.Kind)
	if err != nil {
		return Item{}, err
	}
	actor, err := actorFor(ctx, tx, a, input.Actor)
	if err != nil {
		return Item{}, err
	}
	assignee := input.Assignee
	if assignee == "" {
		assignee = actor
	}
	if assignee != a.ID {
		if assignee != actor && !a.has(GrantManageBoard) {
			return Item{}, ErrForbidden
		}
		p, err := readPrincipal(ctx, tx, assignee)
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrForbidden
		}
		if err != nil {
			return Item{}, err
		}
		if _, err := s.boardFor(ctx, tx, access{Principal: p}, b.ID); err != nil {
			return Item{}, err
		}
	}
	fields := mergeFields(nil, input.Fields)
	// A trigger on an item that is not blocking means "wait for this condition". On a blocking action
	// the work is stuck now, so the trigger is only a description and the item is not made to wait.
	if (k.Key == "action" || k.Key == "todo") && fieldString(fields, "trigger") != "" && fields["trigger_pending"] == nil && !fieldBool(fields, "blocking") {
		fields["trigger_pending"] = json.RawMessage("true")
	}
	// A null value is allowed only as an explicit removal on update.
	for key, value := range input.Fields {
		if value == nil || strings.TrimSpace(string(value)) == "null" {
			return Item{}, fmt.Errorf("%w: null field %s", ErrInvalid, key)
		}
	}
	if err := checkPatch(a, k, input.Fields); err != nil {
		return Item{}, err
	}
	if err := s.validateFields(ctx, tx, k, b.ID, fields); err != nil {
		return Item{}, err
	}
	now := time.Now().UTC()
	i := Item{BoardID: b.ID, Kind: k.Key, KindVersion: k.Version, Subject: input.Subject, Body: input.Body, Fields: fields,
		State: k.Initial, Revision: 1, CreatedAt: now, UpdatedAt: now, Author: actor, UpdatedBy: actor, Assignee: assignee, AuthorPrincipal: a.ID, UpdatedByPrincipal: a.ID}
	setAttention(&i, k)
	err = tx.QueryRowContext(ctx, `INSERT INTO items(id,board_id,kind,kind_version,revision,payload)
		SELECT value+1,?,?,?,?, '{}' FROM board_sequences WHERE name='item' AND value<9223372036854775807
		RETURNING id`, b.ID, k.Key, k.Version, i.Revision).Scan(&i.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, fmt.Errorf("%w: item IDs exhausted", ErrConflict)
	}
	if err != nil {
		return Item{}, err
	}
	if err := s.saveItem(ctx, tx, a, i, i.Revision, "posted", now); err != nil {
		return Item{}, err
	}
	if b.Archived {
		if err := s.setArchived(ctx, tx, a, b.ID, false, reasonPost, now); err != nil {
			return Item{}, err
		}
	}
	return i, nil
}

func mergeFields(existing, patch map[string]json.RawMessage) map[string]json.RawMessage {
	fields := make(map[string]json.RawMessage, len(existing)+len(patch))
	for key, value := range existing {
		fields[key] = value
	}
	for key, value := range patch {
		if strings.TrimSpace(string(value)) == "null" {
			delete(fields, key)
			continue
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, value); err == nil {
			fields[key] = compact.Bytes()
		} else {
			fields[key] = value
		}
	}
	return fields
}

func checkPatch(a access, k Kind, patch map[string]json.RawMessage) error {
	for key := range patch {
		known := false
		for _, f := range k.Fields {
			if f.Key == key {
				if f.IntegrationOnly && !a.isIntegration() {
					return fmt.Errorf("%w: field %s requires an integration writer", ErrForbidden, key)
				}
				known = true
				break
			}
		}
		if !known {
			return unknownFieldError(k, key)
		}
	}
	return nil
}

func checkIntegrationPatch(a access, k Kind, patch map[string]json.RawMessage) error {
	if !a.isIntegration() {
		return ErrForbidden
	}
	if err := checkPatch(a, k, patch); err != nil {
		return err
	}
	for _, f := range k.Fields {
		if _, ok := patch[f.Key]; ok && !f.IntegrationOnly {
			return fmt.Errorf("%w: field %s is not integration-only", ErrInvalid, f.Key)
		}
	}
	return nil
}

func (s *Service) enabledKind(ctx context.Context, tx *sql.Tx, b boardRecord, key string) (Kind, error) {
	keys, err := s.configuredKeys(ctx, tx, b)
	if err != nil {
		return Kind{}, err
	}
	if !slices.Contains(keys, key) {
		return Kind{}, fmt.Errorf("%w: kind is not enabled", ErrInvalid)
	}
	if err := s.unavailableKind(ctx, tx, key); err != nil {
		return Kind{}, err
	}
	return s.loadKind(ctx, tx, key, 0)
}

func sameFields(left, right map[string]json.RawMessage, ignore string) bool {
	equal := func(a, b map[string]json.RawMessage) bool {
		for k, v := range a {
			if k != ignore && !bytes.Equal(v, b[k]) {
				return false
			}
		}
		return true
	}
	return equal(left, right) && equal(right, left)
}

func checkRevision(i Item, expected int64) error {
	if expected <= 0 {
		return ErrInvalid
	}
	if expected != i.Revision {
		return ErrConflict
	}
	return nil
}

func checkGeneration(i Item, expected *int64) error {
	if expected == nil {
		return nil
	}
	if *expected < 0 {
		return ErrInvalid
	}
	if *expected != i.StorageGeneration {
		return ErrConflict
	}
	return nil
}

func protectedFieldsChanged(k Kind, before, after map[string]json.RawMessage) bool {
	for _, field := range k.Fields {
		if field.IntegrationOnly && !bytes.Equal(before[field.Key], after[field.Key]) {
			return true
		}
	}
	return false
}

func setItemFields(i *Item, before, after Kind, fields map[string]json.RawMessage) {
	if protectedFieldsChanged(before, i.Fields, fields) ||
		(before.Key != after.Key || before.Version != after.Version) && protectedFieldsChanged(after, i.Fields, fields) {
		i.StorageGeneration++
	}
	i.Fields = fields
}

func setRevision(i *Item, now time.Time, a access, actor string) {
	i.Revision++
	if !now.After(i.UpdatedAt) {
		now = i.UpdatedAt.Add(time.Nanosecond)
	}
	i.UpdatedAt = now
	i.UpdatedBy = actor
	i.UpdatedByPrincipal = a.ID
}

func canEdit(a access, i Item, actor string) bool {
	return a.Role != Human && (a.has(GrantManageBoard) || a.ID == i.AuthorPrincipal || actor == i.Author)
}

func (s *Service) Update(ctx context.Context, cred Credential, id, expected int64, input UpdateInput) (Item, error) {
	return s.update(ctx, cred, id, expected, input, true)
}

// UpdateAuthored is the author-side update exposed through the board tools.
func (s *Service) UpdateAuthored(ctx context.Context, cred Credential, id, expected int64, input UpdateInput) (Item, error) {
	return s.update(ctx, cred, id, expected, input, false)
}

func (s *Service) update(ctx context.Context, cred Credential, id, expected int64, input UpdateInput, humanRedaction bool) (Item, error) {
	grant := GrantUpdate
	if input.RedactPrevious && humanRedaction {
		grant = 0
	}
	return authorized(ctx, s, cred, grant, func(tx *sql.Tx, a access) (Item, error) {
		if input.RedactPrevious && !(a.has(GrantUpdate) || humanRedaction && a.Role == Human && a.has(GrantRead|GrantRespond)) {
			return Item{}, ErrForbidden
		}
		i, b, err := s.itemFor(ctx, tx, a, id)
		if err != nil {
			return Item{}, err
		}
		actor, err := actorFor(ctx, tx, a, input.Actor)
		if err != nil {
			return Item{}, err
		}
		if input.RedactPrevious {
			standalone := !input.editsContent() && input.ChangeNote == "" && !input.ReopenAnswered
			if a.Role == Human {
				if !humanRedaction || !standalone || input.Actor != "" || !a.has(GrantRead|GrantRespond) {
					return Item{}, ErrForbidden
				}
			} else if !a.has(GrantUpdate) || a.ID != i.AuthorPrincipal || actor != i.Author {
				return Item{}, ErrForbidden
			}
			if err := checkRevision(i, expected); err != nil {
				return Item{}, err
			}
			if standalone {
				return s.redactExistingChange(ctx, tx, a, i)
			}
			if input.ForceRefresh || input.IntegrationOnlyUpdate {
				return Item{}, fmt.Errorf("%w: redact_previous cannot be combined with force_refresh or integration_only_update", ErrInvalid)
			}
		}
		note, err := changeNote(input.ChangeNote)
		if err != nil {
			return Item{}, err
		}
		rekind := input.Kind != "" && input.Kind != i.Kind
		integrationUpdate := input.Kind != "" || input.ForceRefresh || input.IntegrationOnlyUpdate || input.ExpectedGeneration != nil
		if integrationUpdate && !a.isIntegration() {
			return Item{}, ErrForbidden
		}
		if !input.IntegrationOnlyUpdate && !canEdit(a, i, actor) {
			return Item{}, ErrForbidden
		}
		if err := checkRevision(i, expected); err != nil {
			return Item{}, err
		}
		reopening := input.ReopenAnswered
		if reopening && (input.Kind != "" || input.ForceRefresh || input.IntegrationOnlyUpdate) {
			return Item{}, fmt.Errorf("%w: reopen_answered cannot be combined with kind, force_refresh or integration_only_update", ErrInvalid)
		}
		if i.Terminal && (!reopening || !reopenable(i)) {
			return Item{}, ErrClosed
		}
		if reopening && !i.Terminal {
			return Item{}, fmt.Errorf("%w: reopen_answered applies only to a decision a human has already answered; this item is open, so edit it without the flag", ErrInvalid)
		}
		if err := checkGeneration(i, input.ExpectedGeneration); err != nil {
			return Item{}, err
		}
		current, err := s.loadKind(ctx, tx, i.Kind, i.KindVersion)
		if err != nil {
			return Item{}, err
		}
		if input.IntegrationOnlyUpdate {
			return s.updateIntegrationFields(ctx, tx, a, i, current, input)
		}
		k := current
		existing := i.Fields
		if rekind {
			if i.StartedAt != nil || i.State != current.Initial && i.SentBack == nil {
				return Item{}, ErrInvalid
			}
			k, err = s.enabledKind(ctx, tx, b, input.Kind)
			if err != nil {
				return Item{}, err
			}
			existing = nil
		}
		if err := checkPatch(a, k, input.Fields); err != nil {
			return Item{}, err
		}
		fields := mergeFields(existing, input.Fields)
		subject, body := i.Subject, i.Body
		if input.Subject != nil {
			subject = *input.Subject
		}
		if input.Body != nil {
			body = *input.Body
		}
		if problem := itemContentProblem(subject, body); problem != "" {
			return Item{}, fmt.Errorf("%w: %s", ErrInvalid, problem)
		}
		if err := s.validateFields(ctx, tx, k, i.BoardID, fields); err != nil {
			return Item{}, err
		}
		before := i
		after := i
		after.Subject, after.Body, after.Fields = subject, body, fields
		if rekind {
			after.Kind = k.Key
		}
		if reopening && sameReviewable(reviewableVersion(before, current), reviewableVersion(after, k)) {
			return Item{}, fmt.Errorf("%w: reopen_answered needs a material change to the subject, body or fields", ErrInvalid)
		}
		if !rekind && !input.ForceRefresh && subject == i.Subject && body == i.Body && sameFields(fields, i.Fields, "") {
			if input.RedactPrevious {
				return s.redactExistingChange(ctx, tx, a, i)
			}
			return i, nil
		}
		ignore := ""
		if i.Kind == "action" || i.Kind == "todo" {
			ignore = "trigger_pending"
		}
		material := rekind || input.ForceRefresh || subject != i.Subject || body != i.Body || !sameFields(fields, i.Fields, ignore)
		i.Subject, i.Body = subject, body
		setItemFields(&i, current, k, fields)
		if rekind {
			i.Kind, i.KindVersion, i.State = k.Key, k.Version, k.Initial
		}
		if reopening {
			if err := reopen(ctx, tx, &i, before, k); err != nil {
				return Item{}, err
			}
		}
		// The agent has answered a send back, so the item waits on the person again.
		if i.SentBack != nil {
			i.State, i.SentBack, i.Read, i.DeferredAt = k.Initial, nil, false, nil
			material = true
		}
		now := time.Now().UTC()
		if material {
			setRevision(&i, now, a, actor)
		} else {
			i.UpdatedBy, i.UpdatedByPrincipal = actor, a.ID
		}
		if k.UnreadOnEdit || rekind || input.ForceRefresh {
			i.Read = false
		}
		change, changed := recordedChange(before, i, current, k, note, reopening, now)
		if changed {
			// The reviewer is told about an edit only if they had seen the item before it:
			// they had read it, had not yet acknowledged an earlier edit, or had answered it.
			seen := before.Read || before.ChangeUnread || reopening
			i.ChangeRevision, i.ChangeAfterRead, i.ChangeUnread, i.ChangeRedacted = i.Revision, seen, seen && !i.Read, false
		}
		setAttention(&i, k)
		if input.RedactPrevious {
			if !changed {
				return Item{}, fmt.Errorf("%w: redact_previous requires a reviewable edit or a redaction-only request", ErrInvalid)
			}
			i, err = s.redactChange(ctx, tx, a, i, expected, change, now)
			if err != nil {
				return Item{}, err
			}
		} else {
			if err := s.saveItem(ctx, tx, a, i, expected, "updated", now); err != nil {
				return Item{}, err
			}
			if changed {
				if err := saveChange(ctx, tx, i, change); err != nil {
					return Item{}, err
				}
			}
		}
		if reopening {
			// Reopening asks the human again, so an archived board comes back the way a post does.
			b, err := s.boardFor(ctx, tx, a, i.BoardID)
			if err != nil {
				return Item{}, err
			}
			if b.Archived {
				if err := s.setArchived(ctx, tx, a, b.ID, false, reasonReopen, now); err != nil {
					return Item{}, err
				}
			}
		}
		return i, nil
	})
}

func (s *Service) updateIntegrationFields(ctx context.Context, tx *sql.Tx, a access, i Item, k Kind, input UpdateInput) (Item, error) {
	if input.ExpectedGeneration == nil || len(input.Fields) == 0 ||
		input.Subject != nil || input.Body != nil || input.Kind != "" || input.ForceRefresh {
		return Item{}, ErrInvalid
	}
	if err := checkIntegrationPatch(a, k, input.Fields); err != nil {
		return Item{}, err
	}
	fields := mergeFields(i.Fields, input.Fields)
	if err := s.validateFields(ctx, tx, k, i.BoardID, fields); err != nil {
		return Item{}, err
	}
	if sameFields(fields, i.Fields, "") {
		return i, nil
	}
	setItemFields(&i, k, k, fields)
	return i, s.saveItem(ctx, tx, a, i, i.Revision, "updated", time.Now().UTC())
}

// MigrateItem explicitly applies a newer version of the same definition.
func (s *Service) MigrateItem(ctx context.Context, cred Credential, id, expected int64, version int, patch map[string]json.RawMessage) (Item, error) {
	return authorized(ctx, s, cred, GrantManageBoard|GrantUpdate, func(tx *sql.Tx, a access) (Item, error) {
		i, _, err := s.itemFor(ctx, tx, a, id)
		if err != nil {
			return Item{}, err
		}
		if err := checkRevision(i, expected); err != nil {
			return Item{}, err
		}
		if i.Terminal {
			return Item{}, ErrClosed
		}
		if version <= i.KindVersion {
			return Item{}, ErrInvalid
		}
		current, err := s.loadKind(ctx, tx, i.Kind, i.KindVersion)
		if err != nil {
			return Item{}, err
		}
		k, err := s.loadKind(ctx, tx, i.Kind, version)
		if err != nil {
			return Item{}, err
		}
		state, ok := k.state(i.State)
		if !ok || state.Terminal != i.Terminal {
			return Item{}, ErrInvalid
		}
		if err := checkPatch(a, k, patch); err != nil {
			return Item{}, err
		}
		fields := mergeFields(i.Fields, patch)
		if err := s.validateFields(ctx, tx, k, i.BoardID, fields); err != nil {
			return Item{}, err
		}
		now := time.Now().UTC()
		setItemFields(&i, current, k, fields)
		i.KindVersion = version
		setRevision(&i, now, a, a.ID)
		if k.UnreadOnEdit {
			i.Read = false
		}
		setAttention(&i, k)
		return i, s.saveItem(ctx, tx, a, i, expected, "migrated", now)
	})
}

func (s *Service) SetRead(ctx context.Context, cred Credential, id, expected int64, read bool) (Item, error) {
	return s.SetReadAs(ctx, cred, id, expected, read, "")
}

func (s *Service) SetReadAs(ctx context.Context, cred Credential, id, expected int64, read bool, human string) (Item, error) {
	return s.changeAttention(ctx, cred, id, expected, "read", human, func(i *Item, _ time.Time) bool {
		// Marking an item read acknowledges its latest authored edit.
		acknowledge := read && i.ChangeUnread
		if i.Read == read && !acknowledge {
			return false
		}
		i.Read = read
		if acknowledge {
			i.ChangeUnread = false
		}
		return true
	})
}

func (s *Service) Defer(ctx context.Context, cred Credential, id, expected int64, deferred bool) (Item, error) {
	return s.DeferAs(ctx, cred, id, expected, deferred, "")
}

func (s *Service) DeferAs(ctx context.Context, cred Credential, id, expected int64, deferred bool, human string) (Item, error) {
	op := "restored"
	if deferred {
		op = "deferred"
	}
	return s.changeAttention(ctx, cred, id, expected, op, human, func(i *Item, now time.Time) bool {
		if (i.DeferredAt != nil) == deferred {
			return false
		}
		i.DeferredAt = nil
		if deferred {
			i.DeferredAt = &now
		}
		return true
	})
}

func (s *Service) changeAttention(ctx context.Context, cred Credential, id, expected int64, op, human string, apply func(*Item, time.Time) bool) (Item, error) {
	return authorized(ctx, s, cred, GrantRespond, func(tx *sql.Tx, caller access) (Item, error) {
		a, err := humanRelay(ctx, tx, caller, human)
		if err != nil {
			return Item{}, err
		}
		if a.Role != Human && a.Role != Administrator {
			return Item{}, ErrForbidden
		}
		i, b, err := s.itemFor(ctx, tx, caller, id)
		if err != nil {
			return Item{}, err
		}
		if a.relayedBy != "" {
			if _, err := s.boardFor(ctx, tx, a, b.ID); err != nil {
				return Item{}, err
			}
		}
		if err := checkRevision(i, expected); err != nil {
			return Item{}, err
		}
		if i.Terminal {
			return Item{}, ErrClosed
		}
		// Deferring would hide it from the agent it is waiting on.
		if op == "deferred" && i.SentBack != nil {
			return Item{}, fmt.Errorf("%w: a sent-back item is waiting on its agent and cannot be deferred", ErrInvalid)
		}
		now := time.Now().UTC()
		if !apply(&i, now) {
			return i, nil
		}
		k, err := s.loadKind(ctx, tx, i.Kind, i.KindVersion)
		if err != nil {
			return Item{}, err
		}
		setAttention(&i, k)
		return i, s.saveItem(ctx, tx, a, i, expected, op, now)
	})
}

func (s *Service) saveItem(ctx context.Context, tx *sql.Tx, a access, i Item, expected int64, op string, now time.Time) error {
	raw, err := json.Marshal(i)
	if err != nil {
		return err
	}
	// Keep the latest authored comparison, which Item does not carry.
	res, err := tx.ExecContext(ctx, `UPDATE items SET kind=?1,kind_version=?2,revision=?3,
		payload=CASE WHEN json_type(payload,'`+changeRecordPath+`') IS NULL THEN ?4
			ELSE json_set(?4,'`+changeRecordPath+`',json(json_extract(payload,'`+changeRecordPath+`'))) END
		WHERE id=?5 AND board_id=?6 AND revision=?7`, i.Kind, i.KindVersion, i.Revision, string(raw), i.ID, i.BoardID, expected)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return s.emit(ctx, tx, a, i, op, now)
}

func (s *Service) List(ctx context.Context, cred Credential, boardID int64, filter ListFilter) (Snapshot, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Snapshot, error) {
		var b boardRecord
		var err error
		if boardID == 0 {
			b, err = s.resolveBoard(ctx, tx, a, 0)
		} else {
			b, err = s.boardFor(ctx, tx, a, boardID)
		}
		if err != nil {
			return Snapshot{}, err
		}
		var out Snapshot
		switch filter.Order {
		case "":
			if filter.PageCursor != "" || filter.ExcludeKind != "" {
				return Snapshot{}, ErrInvalid
			}
			out, err = listItemsByID(ctx, tx, b, filter)
		case OrderRecentTerminal:
			out, err = listRecentTerminal(ctx, tx, b, filter)
		default:
			return Snapshot{}, ErrInvalid
		}
		if err != nil {
			return Snapshot{}, err
		}
		if filter.IncludeComments && filter.Order == "" {
			if out.Comments, err = sentComments(ctx, tx, b.ID, a.ID, out.Items); err != nil {
				return Snapshot{}, err
			}
		}
		if filter.IncludeDefinitions {
			type kindVersion struct {
				key     string
				version int
			}
			seen := make(map[kindVersion]bool)
			for _, item := range out.Items {
				key := kindVersion{item.Kind, item.KindVersion}
				if seen[key] {
					continue
				}
				kind, err := s.loadKind(ctx, tx, key.key, key.version)
				if err != nil {
					return Snapshot{}, err
				}
				out.Definitions = append(out.Definitions, kind)
				seen[key] = true
			}
		}
		return out, nil
	})
}

func listItemsByID(ctx context.Context, tx *sql.Tx, b boardRecord, filter ListFilter) (Snapshot, error) {
	counts, err := countItems(ctx, tx, b.ID)
	if err != nil {
		return Snapshot{}, err
	}
	out := Snapshot{Items: []Item{}, Counts: counts, Cursor: makeCursor(b.ID, b.head)}
	limit := pageLimit(filter.Limit)
	rows, err := tx.QueryContext(ctx, `SELECT payload FROM items WHERE board_id=? AND id>?
			AND (?='' OR kind=?) AND (?='' OR state=?) AND (? OR terminal=0)
			AND (? OR deferred=0 OR terminal=1) ORDER BY id LIMIT ?`, b.ID, filter.AfterID, filter.Kind, filter.Kind,
		filter.State, filter.State, filter.IncludeClosed, filter.IncludeDeferred, limit+1)
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Items) == limit {
			out.NextID = out.Items[limit-1].ID
			break
		}
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return Snapshot{}, err
		}
		i, err := decodeItem(raw)
		if err != nil {
			return Snapshot{}, err
		}
		out.Items = append(out.Items, i)
	}
	if err := rows.Close(); err != nil {
		return Snapshot{}, err
	}
	if err := rows.Err(); err != nil {
		return Snapshot{}, err
	}
	return out, nil
}

func countItems(ctx context.Context, tx *sql.Tx, boardID int64) (Counts, error) {
	counts := Counts{ByKind: map[string]ItemCounts{}}
	rows, err := tx.QueryContext(ctx, `SELECT i.kind,`+countItemStates+
		` FROM items i WHERE i.board_id=? GROUP BY i.kind`, boardID)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var c ItemCounts
		if err := rows.Scan(&key, &c.Open, &c.Deferred, &c.Closed, &c.Unread, &c.Ready, &c.Returned); err != nil {
			return counts, err
		}
		counts.addKind(key, c)
	}
	return counts, rows.Err()
}
