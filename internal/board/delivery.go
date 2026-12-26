package board

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The sequence is a durable SQLite event ID,
// independent of timestamps and acknowledgment.
func makeCursor(boardID, sequence int64) string {
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[:8], uint64(boardID))
	binary.BigEndian.PutUint64(raw[8:], uint64(sequence))
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func parseCursor(cursor string) (boardID, sequence int64, err error) {
	if len(cursor) != 22 {
		return 0, 0, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != 16 {
		return 0, 0, ErrInvalid
	}
	boardID = int64(binary.BigEndian.Uint64(raw[:8]))
	sequence = int64(binary.BigEndian.Uint64(raw[8:]))
	if boardID <= 0 || sequence < 0 {
		return 0, 0, ErrInvalid
	}
	return boardID, sequence, nil
}

// A cross-board cursor remembers the latest retention version it observed
// so old gaps don't interrupt paging through retained events.
func makeCrossBoardCursor(sequence, version int64) string {
	var raw [24]byte
	binary.BigEndian.PutUint64(raw[8:16], uint64(sequence))
	binary.BigEndian.PutUint64(raw[16:], uint64(version))
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func parseCrossBoardCursor(cursor string) (sequence, version int64, err error) {
	if len(cursor) != 32 {
		return 0, 0, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || binary.BigEndian.Uint64(raw[:8]) != 0 {
		return 0, 0, ErrInvalid
	}
	sequence = int64(binary.BigEndian.Uint64(raw[8:16]))
	version = int64(binary.BigEndian.Uint64(raw[16:]))
	if sequence < 0 || version < 0 {
		return 0, 0, ErrInvalid
	}
	return sequence, version, nil
}

func (s *Service) emit(ctx context.Context, tx *sql.Tx, a access, i Item, op string, now time.Time) error {
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO events(board_id,item_id,revision,operation,at,principal_id,relayed_by) VALUES(?,?,?,?,?,?,?) RETURNING id`,
		i.BoardID, i.ID, i.Revision, op, now.Format(time.RFC3339Nano), a.ID, a.relayedBy).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE boards SET event_head=? WHERE id=?`, id, i.BoardID); err != nil {
		return err
	}
	var cutoff int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM events WHERE board_id=? ORDER BY id DESC LIMIT 1 OFFSET ?`, i.BoardID, s.settings().EventRetention).Scan(&cutoff)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return pruneEvents(ctx, tx, i.BoardID, cutoff)
}

func pruneEvents(ctx context.Context, tx *sql.Tx, boardID, through int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE board_id=? AND id<=?`, boardID, through); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE board_sequences SET value=value+1 WHERE name='event_prune'
		AND EXISTS(SELECT 1 FROM boards WHERE id=? AND event_floor<?)`, boardID, through); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE boards SET event_floor=?,
		event_prune_version=(SELECT value FROM board_sequences WHERE name='event_prune')
		WHERE id=? AND event_floor<?`, through, boardID, through)
	return err
}

// PruneEvents is a local maintenance operation. Pending inbox notices and
// receipts have separate lifetimes and remain recoverable.
func (s *Service) PruneEvents(ctx context.Context, cursor string) error {
	id, sequence, err := parseCursor(cursor)
	if err != nil {
		return err
	}
	_, err = transact(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		var head int64
		err := tx.QueryRowContext(ctx, `SELECT event_head FROM boards WHERE namespace=? AND id=?`, s.settings().Namespace, id).Scan(&head)
		if errors.Is(err, sql.ErrNoRows) {
			return struct{}{}, ErrNotFound
		}
		if err != nil {
			return struct{}{}, err
		}
		if sequence > head {
			return struct{}{}, ErrInvalid
		}
		return struct{}{}, pruneEvents(ctx, tx, id, sequence)
	})
	return err
}

const eventBoards = ` FROM boards b WHERE (?=0 OR b.id=?)` + boardAccess

// EventsHead captures a cursor for the same scope as Events without reading event rows.
func (s *Service) EventsHead(ctx context.Context, cred Credential, boardID int64) (string, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (string, error) {
		args, err := s.deliveryScope(ctx, tx, a, boardID)
		if err != nil {
			return "", err
		}
		var head, version int64
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(b.event_head),0),
			COALESCE(MAX(b.event_prune_version),0)`+eventBoards, args...).Scan(&head, &version)
		if err != nil {
			return "", err
		}
		if boardID == 0 {
			return makeCrossBoardCursor(head, version), nil
		}
		return makeCursor(boardID, head), nil
	})
}

func (s *Service) Events(ctx context.Context, cred Credential, boardID int64, cursor string, limit int) (EventPage, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (EventPage, error) {
		var sequence, knownVersion int64
		args, err := s.deliveryScope(ctx, tx, a, boardID)
		if err != nil {
			return EventPage{}, err
		}
		if cursor != "" {
			if boardID == 0 {
				sequence, knownVersion, err = parseCrossBoardCursor(cursor)
			} else {
				var id int64
				id, sequence, err = parseCursor(cursor)
				if err == nil && id != boardID {
					err = ErrInvalid
				}
			}
			if err != nil {
				return EventPage{}, err
			}
		}
		var head, floor, version, gapVersion int64
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(b.event_head),0),COALESCE(MAX(b.event_floor),0),
			COALESCE(MAX(b.event_prune_version),0),
			COALESCE(MAX(CASE WHEN b.event_floor>? THEN b.event_prune_version END),0)`+eventBoards,
			append([]any{sequence}, args...)...).Scan(&head, &floor, &version, &gapVersion)
		if err != nil {
			return EventPage{}, err
		}
		if boardID != 0 && sequence > head {
			return EventPage{}, ErrInvalid
		}
		out := EventPage{Events: []Event{}}
		cursorFor := func(id int64) string {
			if boardID == 0 {
				return makeCrossBoardCursor(id, max(knownVersion, version))
			}
			return makeCursor(boardID, id)
		}
		out.Cursor = cursorFor(sequence)
		if (boardID != 0 && sequence < floor) || (boardID == 0 && cursor != "" && gapVersion > knownVersion) {
			out.Resnapshot = true
			if boardID == 0 {
				out.Cursor = cursorFor(head)
			}
			return out, nil
		}
		limit = pageLimit(limit)
		rows, err := tx.QueryContext(ctx, `SELECT id,board_id,item_id,revision,operation,at,principal_id,relayed_by FROM events
			WHERE board_id IN (SELECT b.id`+eventBoards+`) AND id>? ORDER BY id LIMIT ?`, append(args, sequence, limit+1)...)
		if err != nil {
			return EventPage{}, err
		}
		defer rows.Close()
		for rows.Next() {
			if len(out.Events) == limit {
				out.More = true
				break
			}
			var e Event
			var at string
			if err := rows.Scan(&e.ID, &e.BoardID, &e.ItemID, &e.Revision, &e.Operation, &at, &e.PrincipalID, &e.RelayedBy); err != nil {
				return EventPage{}, err
			}
			e.At, err = time.Parse(time.RFC3339Nano, at)
			if err != nil {
				return EventPage{}, err
			}
			out.Events = append(out.Events, e)
			out.Cursor = cursorFor(e.ID)
		}
		return out, rows.Err()
	})
}

func (s *Service) deliveryScope(ctx context.Context, tx *sql.Tx, a access, boardID int64) ([]any, error) {
	if boardID == 0 {
		if !a.isIntegration() {
			return nil, ErrInvalid
		}
	} else if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
		return nil, err
	}
	return append([]any{boardID, boardID}, s.boardArgs(a)...), nil
}

// WaitEvents polls without holding a transaction while waiting. It repeats the
// authentication and board checks on each read.
func (s *Service) WaitEvents(ctx context.Context, cred Credential, boardID int64, cursor string, limit int, wait time.Duration) (EventPage, error) {
	if wait <= 0 {
		return s.Events(ctx, cred, boardID, cursor, limit)
	}
	timer := time.NewTimer(min(wait, 30*time.Second))
	defer timer.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		page, err := s.Events(ctx, cred, boardID, cursor, limit)
		if err != nil || page.Resnapshot || len(page.Events) > 0 {
			return page, err
		}
		select {
		case <-ctx.Done():
			return EventPage{}, ctx.Err()
		case <-timer.C:
			return s.Events(ctx, cred, boardID, cursor, limit)
		case <-ticker.C:
		}
	}
}

func writeNotice(ctx context.Context, tx *sql.Tx, boardID int64, feedback []acceptedFeedback, now time.Time) error {
	if len(feedback) == 0 {
		return nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO notices(board_id) VALUES(?) RETURNING id`, boardID).Scan(&id)
	if err != nil {
		return err
	}
	recipients := map[string][]acceptedFeedback{}
	for _, f := range feedback {
		recipients[f.recipient] = append(recipients[f.recipient], f)
	}
	for recipient, entries := range recipients {
		notice := Notice{ID: id, BoardID: boardID, At: now}
		for _, f := range entries {
			notice.Feedback = append(notice.Feedback, f.ref)
		}
		// At most 16 bounded entries; refs keep full feedback available.
		notice.Summary = feedbackSummary(entries)
		raw, err := json.Marshal(notice)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notice_recipients(notice_id,recipient,payload) VALUES(?,?,?)`, id, recipient, string(raw)); err != nil {
			return err
		}
	}
	return nil
}

func feedbackSummary(entries []acceptedFeedback) string {
	var summary strings.Builder
	for _, f := range entries {
		status, noteLimit := f.ref.Result, 96
		switch {
		case status == "sent_back":
			// The reason is what the agent acts on, so it gets more room.
			status, noteLimit = "SENT BACK, NOT done", 512
		case status == "commented" && f.sentBack:
			status = "commented (still sent back, NOT done)"
		case status == "commented":
			status = "commented (still open)"
		}
		fmt.Fprintf(&summary, "Item %d %s (%s): %s\n", f.ref.ItemID, status, f.ref.Action, boardUTF8Prefix(f.subject, 128))
		if f.ref.AttachmentCount > 0 {
			fmt.Fprintf(&summary, "Attached images: %d\n", f.ref.AttachmentCount)
		}
		if f.ref.Result != "sent_back" {
			if f.note != "" {
				fmt.Fprintln(&summary, boardUTF8Prefix(f.note, noteLimit))
			}
			continue
		}
		if f.note != "" {
			short := boardUTF8Prefix(f.note, noteLimit)
			fmt.Fprintf(&summary, "Reason: %s\n", short)
			if short != f.note {
				fmt.Fprintln(&summary, "The reason is shortened; read all of it with board_receipt.")
			}
		}
		if f.annotations > 0 {
			fmt.Fprintf(&summary, "Annotations: %d; read them with board_receipt.\n", f.annotations)
		}
		if f.note == "" && f.annotations == 0 {
			if f.ref.AttachmentCount > 0 {
				fmt.Fprintln(&summary, "The reason is in the images; read them with board_receipt.")
			} else {
				fmt.Fprintln(&summary, "The images that gave the reason have been removed.")
			}
		}
		what := "The action"
		if f.kind == "todo" {
			what = "The todo was not started. It"
		}
		fmt.Fprintln(&summary, what+" waits for you: rewrite, replace or resolve it. Never treat it as done.")
	}
	return summary.String()
}

func (s *Service) Inbox(ctx context.Context, cred Credential, boardID int64, limit int) ([]Notice, error) {
	return authorized(ctx, s, cred, GrantInbox, func(tx *sql.Tx, a access) ([]Notice, error) {
		scope, err := s.deliveryScope(ctx, tx, a, boardID)
		if err != nil {
			return nil, err
		}
		args := append([]any{a.ID}, scope...)
		rows, err := tx.QueryContext(ctx, `SELECT r.payload, r.wake_claim IS NOT NULL FROM notice_recipients r JOIN notices n ON n.id=r.notice_id
			JOIN boards b ON b.id=n.board_id WHERE r.recipient=? AND r.acked=0 AND (?=0 OR b.id=?)`+boardAccess+
			` ORDER BY n.id LIMIT ?`, append(args, pageLimit(limit))...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Notice{}
		for rows.Next() {
			var raw string
			var claimed bool
			var notice Notice
			if err := rows.Scan(&raw, &claimed); err != nil {
				return nil, err
			}
			if err := json.Unmarshal([]byte(raw), &notice); err != nil {
				return nil, err
			}
			notice.WakeClaimed = claimed
			out = append(out, notice)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, notice := range out {
			for index := range notice.Feedback {
				ref := &notice.Feedback[index]
				if ref.Actor != "" {
					continue
				}
				// Notices queued before actor names were recorded can recover
				// the original actor principal from the accompanying receipt.
				err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(p.display_name,''),p.id,?)
					FROM receipts r LEFT JOIN principals p ON p.id=json_extract(r.payload,'$.actor')
					WHERE r.board_id=? AND r.actor_id=? AND r.action_id=?`,
					ref.PrincipalID, notice.BoardID, ref.PrincipalID, ref.ActionID).Scan(&ref.Actor)
				if errors.Is(err, sql.ErrNoRows) {
					ref.Actor = ref.PrincipalID
				} else if err != nil {
					return nil, err
				}
			}
		}
		return out, nil
	})
}

// SetWakeClaim reserves a wake attempt without acknowledging pending feedback.
// Only the owner can release its claim after a known unsuccessful submission.
func (s *Service) SetWakeClaim(ctx context.Context, cred Credential, boardID int64, ids []int64, claim string, release bool) (int, error) {
	return authorized(ctx, s, cred, GrantInbox, func(tx *sql.Tx, a access) (int, error) {
		if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
			return 0, err
		}
		if len(ids) == 0 || len(ids) > 100 || !identifier.MatchString(claim) {
			return 0, ErrInvalid
		}
		statement := `UPDATE notice_recipients SET wake_claim=? WHERE wake_claim IS NULL`
		if release {
			statement = `UPDATE notice_recipients SET wake_claim=NULL WHERE wake_claim=?`
		}
		statement += ` AND notice_id=? AND recipient=? AND acked=0
			AND EXISTS(SELECT 1 FROM notices WHERE id=? AND board_id=?)`
		var changed int
		for _, id := range ids {
			if id <= 0 {
				return 0, ErrInvalid
			}
			res, err := tx.ExecContext(ctx, statement, claim, id, a.ID, id, boardID)
			if err != nil {
				return 0, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return 0, err
			}
			changed += int(n)
		}
		return changed, nil
	})
}

func (s *Service) Acknowledge(ctx context.Context, cred Credential, boardID int64, ids []int64) (int, error) {
	return authorized(ctx, s, cred, GrantInbox, func(tx *sql.Tx, a access) (int, error) {
		scope, err := s.deliveryScope(ctx, tx, a, boardID)
		if err != nil {
			return 0, err
		}
		if len(ids) == 0 || len(ids) > 200 {
			return 0, ErrInvalid
		}
		var count int
		for _, id := range ids {
			if id <= 0 {
				return 0, ErrInvalid
			}
			args := append([]any{id, a.ID, id}, scope...)
			res, err := tx.ExecContext(ctx, `UPDATE notice_recipients SET acked=1 WHERE notice_id=? AND recipient=? AND acked=0
				AND EXISTS(SELECT 1 FROM notices n JOIN boards b ON b.id=n.board_id WHERE n.id=? AND (?=0 OR b.id=?)`+
				boardAccess+`)`, args...)
			if err != nil {
				return 0, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return 0, err
			}
			count += int(n)
		}
		return count, nil
	})
}
