package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// changeRecordPath is where the latest authored comparison lives inside the
// item row's payload. Item does not decode it, so lists and events never carry
// it, and older service versions read the row as an ordinary item.
const changeRecordPath = "$.change_record"

const maxChangeNote = 480

// changeNote trims the note and checks that it is plain text of at most 480 bytes.
func changeNote(note string) (string, error) {
	note = strings.TrimSpace(strings.ReplaceAll(note, "\r\n", "\n"))
	if !validText(note, maxChangeNote, false) || strings.ContainsFunc(note, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", fmt.Errorf("%w: change_note must be plain text (no control characters other than newlines and tabs) of at most %d bytes after trimming", ErrInvalid, maxChangeNote)
	}
	return note, nil
}

// reviewableVersion is the content a human reviews: kind, subject, body and
// authored fields. Integration-only fields and trigger readiness are left out.
func reviewableVersion(i Item, k Kind) ItemVersion {
	fields := make(map[string]json.RawMessage, len(i.Fields))
	for key, value := range i.Fields {
		if key == "trigger_pending" && (i.Kind == "action" || i.Kind == "todo") {
			continue
		}
		if k.integrationOnly(key) {
			continue
		}
		fields[key] = value
	}
	return ItemVersion{Revision: i.Revision, Kind: i.Kind, KindVersion: i.KindVersion, Subject: i.Subject, Body: i.Body,
		Fields: fields, UpdatedAt: i.UpdatedAt, UpdatedBy: i.UpdatedBy}
}

func (k Kind) integrationOnly(key string) bool {
	for _, f := range k.Fields {
		if f.Key == key {
			return f.IntegrationOnly
		}
	}
	return false
}

func sameReviewable(a, b ItemVersion) bool {
	return a.Kind == b.Kind && a.Subject == b.Subject && a.Body == b.Body && sameFields(a.Fields, b.Fields, "")
}

func saveChange(ctx context.Context, tx *sql.Tx, i Item, change ItemChange) error {
	raw, err := json.Marshal(change)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE items SET payload=json_set(payload,'`+changeRecordPath+`',json(?)) WHERE id=? AND board_id=?`, string(raw), i.ID, i.BoardID)
	return err
}

// ItemChange returns the latest authored comparison for an item the caller can read.
func (s *Service) ItemChange(ctx context.Context, cred Credential, itemID int64) (ItemChange, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (ItemChange, error) {
		i, _, err := s.itemFor(ctx, tx, a, itemID)
		if err != nil {
			return ItemChange{}, err
		}
		change, err := readChange(ctx, tx, i)
		change.Pending = i.ChangeUnread && !i.Terminal
		return change, err
	})
}

func readChange(ctx context.Context, tx *sql.Tx, i Item) (ItemChange, error) {
	if i.ChangeRevision == 0 {
		return ItemChange{}, ErrNotFound
	}
	var raw sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT json_extract(payload,'`+changeRecordPath+`') FROM items WHERE id=? AND board_id=?`, i.ID, i.BoardID).Scan(&raw); err != nil {
		return ItemChange{}, err
	}
	if !raw.Valid {
		return ItemChange{}, ErrNotFound
	}
	var change ItemChange
	err := json.Unmarshal([]byte(raw.String), &change)
	return change, err
}

// reopenable reports whether a terminal item is a built-in decision whose
// outcome is a submitted human answer, outside first-run setup.
func reopenable(i Item) bool {
	return i.Terminal && i.Kind == "decision" && i.Outcome == "answer" && i.ResolvedByRole == Human && i.AuthorPrincipal != onboardingPrincipal
}

// priorAnswer captures the answer a decision had before reopening, with the
// option label from the answered version so a removed option stays readable.
func priorAnswer(ctx context.Context, tx *sql.Tx, i Item) (*PriorAnswer, error) {
	prior := &PriorAnswer{Revision: i.Revision, Choice: i.Choice, Note: i.Note, ResolvedBy: i.ResolvedBy, At: i.UpdatedAt, Stale: true}
	if raw := i.Fields["options"]; raw != nil && i.Choice != "" && i.Choice != "other" {
		if options, err := parseOptions(raw); err == nil {
			for _, option := range options.Options {
				if option.ID == i.Choice {
					prior.ChoiceLabel = option.Label
				}
			}
		}
	}
	var payload string
	err := tx.QueryRowContext(ctx, `WITH matches AS (
		SELECT payload,board_id FROM receipts UNION ALL SELECT payload,board_id FROM imported_receipts
	) SELECT payload FROM matches WHERE board_id=? AND json_extract(payload,'$.item.id')=? AND json_extract(payload,'$.item.revision')=?
		AND json_extract(payload,'$.action')='answer' LIMIT 1`, i.BoardID, i.ID, i.Revision).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		// Without a receipt the answered revision is unknown; the closed revision is not it.
		prior.Revision = 0
		return prior, nil
	}
	if err != nil {
		return nil, err
	}
	var receipt Receipt
	if err := json.Unmarshal([]byte(payload), &receipt); err != nil {
		return nil, err
	}
	prior.ActionID, prior.Revision, prior.At = receipt.ActionID, receipt.OriginalRevision, receipt.At
	return prior, nil
}

// reopen returns an answered decision to its initial state, unread, and keeps
// the answer as stale history. Receipts and deliveries are not touched.
func reopen(ctx context.Context, tx *sql.Tx, i *Item, answered Item, k Kind) error {
	prior, err := priorAnswer(ctx, tx, answered)
	if err != nil {
		return err
	}
	i.PriorAnswer = prior
	i.State, i.Terminal = k.Initial, false
	i.Outcome, i.Choice, i.Note, i.ResolvedBy, i.ResolvedByRole = "", "", "", "", ""
	// A reopened decision returns to the open queue even if it was deferred when answered.
	i.Read, i.DeferredAt = false, nil
	return nil
}

func recordedChange(before, after Item, beforeKind, afterKind Kind, note string, reopened bool, now time.Time) (ItemChange, bool) {
	b, a := reviewableVersion(before, beforeKind), reviewableVersion(after, afterKind)
	if sameReviewable(b, a) {
		return ItemChange{}, false
	}
	return ItemChange{ItemID: after.ID, Before: b, After: a, Note: note, Reopened: reopened, At: now}, true
}
