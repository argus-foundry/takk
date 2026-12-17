package board

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Board event reasons.
const (
	reasonOwner              = "owner"
	reasonRequest            = "request"
	reasonPost               = "post"
	reasonReopen             = "reopen"
	reasonOnboardingComplete = "onboarding_complete"
)

// BoardEvent is one archive or unarchive of a board.
type BoardEvent struct {
	ID          int64     `json:"id"`
	BoardID     int64     `json:"board_id"`
	Operation   string    `json:"operation"`
	At          time.Time `json:"at"`
	PrincipalID string    `json:"principal_id"`
	Reason      string    `json:"reason"`
}

// AllowArchivingHostBoards controls whether humans may archive boards that
// have an external key. Embedding hosts manage those boards by default.
func (s *Service) AllowArchivingHostBoards(allow bool) { s.archiveHostBoards.Store(allow) }

// ArchivingHostBoardsAllowed reports the current AllowArchivingHostBoards value.
func (s *Service) ArchivingHostBoardsAllowed() bool { return s.archiveHostBoards.Load() }

// ArchiveBoard removes a board from Decide's rail. Items, history and access
// are kept. Only humans who can respond and administrators may archive.
func (s *Service) ArchiveBoard(ctx context.Context, cred Credential, id int64) (Board, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Board, error) {
		if (a.Role != Human && a.Role != Administrator) || !a.has(GrantRespond) {
			return Board{}, ErrForbidden
		}
		b, err := s.boardFor(ctx, tx, a, id)
		if err != nil {
			return Board{}, err
		}
		if b.ExternalKey != "" && !s.archiveHostBoards.Load() {
			return Board{}, fmt.Errorf("%w: the host manages this board", ErrForbidden)
		}
		if b.Archived {
			return b.Board, nil
		}
		if err := s.setArchived(ctx, tx, a, b.ID, true, reasonOwner, time.Now().UTC()); err != nil {
			return Board{}, err
		}
		b, err = s.boardFor(ctx, tx, a, id)
		return b.Board, err
	})
}

// UnarchiveBoard returns an archived board to Decide's rail. Any principal
// that can read the board may unarchive it.
func (s *Service) UnarchiveBoard(ctx context.Context, cred Credential, id int64) (Board, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Board, error) {
		b, err := s.boardFor(ctx, tx, a, id)
		if err != nil || !b.Archived {
			return b.Board, err
		}
		if err := s.setArchived(ctx, tx, a, b.ID, false, reasonRequest, time.Now().UTC()); err != nil {
			return Board{}, err
		}
		b, err = s.boardFor(ctx, tx, a, id)
		return b.Board, err
	})
}

// BoardEvents lists a board's archive history, oldest first.
func (s *Service) BoardEvents(ctx context.Context, cred Credential, id int64) ([]BoardEvent, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) ([]BoardEvent, error) {
		if _, err := s.boardFor(ctx, tx, a, id); err != nil {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id,board_id,operation,at,principal_id,reason FROM board_events WHERE board_id=? ORDER BY id`, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []BoardEvent{}
		for rows.Next() {
			var e BoardEvent
			var at string
			if err := rows.Scan(&e.ID, &e.BoardID, &e.Operation, &at, &e.PrincipalID, &e.Reason); err != nil {
				return nil, err
			}
			if e.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, rows.Err()
	})
}

// setArchived changes the board's state and records a board event.
func (s *Service) setArchived(ctx context.Context, tx *sql.Tx, a access, id int64, archived bool, reason string, now time.Time) error {
	at, operation := sql.NullString{String: now.Format(time.RFC3339Nano), Valid: true}, "archived"
	if !archived {
		at, operation = sql.NullString{}, "unarchived"
	}
	// Only a change of state is recorded, so repeated posts to an archived board in one
	// transaction write one unarchive event.
	result, err := tx.ExecContext(ctx, `UPDATE boards SET archived_at=? WHERE id=? AND (archived_at IS NULL)=?`, at, id, archived)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO board_events(board_id,operation,at,principal_id,reason) VALUES(?,?,?,?,?)`,
		id, operation, now.Format(time.RFC3339Nano), a.ID, reason)
	return err
}
