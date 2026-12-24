package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// PrepareLocalReview is for the local operator CLI. It grants the registered
// reviewer access to the active board of the supplied agent. A subsequent
// explicit membership denial remains in effect.
func (s *Service) PrepareLocalReview(ctx context.Context, agent, human Credential) (Board, error) {
	return authorized(ctx, s, agent, GrantRead, func(tx *sql.Tx, a access) (Board, error) {
		reviewer, err := s.withAccess(ctx, tx, human, GrantRead|GrantRespond)
		if err != nil {
			return Board{}, err
		}
		if a.Role != Agent || a.boardID != 0 || reviewer.Role != Human || reviewer.boardID != 0 || human.browser {
			return Board{}, ErrForbidden
		}
		b, err := s.resolveBoard(ctx, tx, a, 0)
		if err != nil {
			return Board{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO members(board_id,principal_id,allowed) VALUES(?,?,1) ON CONFLICT DO NOTHING`, b.ID, reviewer.ID)
		return b.Board, err
	})
}

const demoMode OwnershipMode = "demo"

// PrepareDemo creates the sample board and all its items in one transaction.
// The board belongs to the reviewer. The agent credential provides the
// registered author without granting the agent access to the sample board.
func (s *Service) PrepareDemo(ctx context.Context, agent, human Credential) (Board, bool, error) {
	type result struct {
		Board
		created bool
	}
	out, err := authorized(ctx, s, human, GrantRead|GrantRespond, func(tx *sql.Tx, reviewer access) (result, error) {
		if human.browser || reviewer.Role != Human || reviewer.boardID != 0 {
			return result{}, ErrForbidden
		}
		a, err := s.withAccess(ctx, tx, agent, GrantPost)
		if err != nil {
			return result{}, err
		}
		if a.Role != Agent || a.boardID != 0 {
			return result{}, ErrForbidden
		}
		b, err := scanBoard(tx.QueryRowContext(ctx, `SELECT `+boardColumns+` FROM boards b
			WHERE b.namespace=? AND b.mode=? AND b.ownership_key=?`, s.settings().Namespace, demoMode, reviewer.ID))
		if err == nil {
			return result{Board: b.Board}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return result{}, err
		}
		b, err = scanBoard(tx.QueryRowContext(ctx, `INSERT INTO boards(namespace,mode,ownership_key,name,owner,kinds)
			VALUES(?,?,?,'Demo board',?,'["decision","fyi","action","todo"]')
			RETURNING `+boardColumns, s.settings().Namespace, demoMode, reviewer.ID, reviewer.ID))
		if err != nil {
			return result{}, err
		}
		for _, sample := range demoItems {
			if _, err := s.postOnBoard(ctx, tx, a, b, sample); err != nil {
				return result{}, err
			}
		}
		return result{Board: b.Board, created: true}, nil
	})
	return out.Board, out.created, err
}

var demoItems = []PostInput{
	{Kind: "decision", Subject: "Choose a rollout plan", Body: "A decision asks you to choose between options.",
		Fields: map[string]json.RawMessage{"options": json.RawMessage(`{
			"options":[{"id":"gradual","label":"Gradual rollout"},{"id":"immediate","label":"Immediate rollout"}],
			"recommended":"gradual","reason":"A gradual rollout limits the impact of problems."
		}`)}},
	{Kind: "fyi", Subject: "The trial is ready", Body: "An FYI shares information. Mark it read when you have seen it."},
	{Kind: "action", Subject: "Check the sample build", Body: "An action asks you to complete a specific step. Mark it Done, or Send it back with the reason you cannot.",
		Fields: map[string]json.RawMessage{"blocking": json.RawMessage("false")}},
	{Kind: "todo", Subject: "Write up what you learned", Body: "A todo tracks work you can start now or defer until later."},
}

// ResetDemo removes sample data. Keep the empty board ID reserved so old
// tickets scoped to the demo can never point at a newly assigned board.
func (s *Service) ResetDemo(ctx context.Context, human Credential) (bool, error) {
	return authorized(ctx, s, human, GrantRead|GrantRespond, func(tx *sql.Tx, a access) (bool, error) {
		if human.browser || a.Role != Human || a.boardID != 0 {
			return false, ErrForbidden
		}
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM boards WHERE namespace=? AND mode=? AND ownership_key=? AND owner=?`,
			s.settings().Namespace, demoMode, a.ID, a.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		for _, statement := range []string{
			`DELETE FROM notice_recipients WHERE notice_id IN (SELECT id FROM notices WHERE board_id=?)`,
			`DELETE FROM notices WHERE board_id=?`,
			`DELETE FROM receipts WHERE board_id=?`,
			`DELETE FROM imported_receipts WHERE board_id=?`,
			`DELETE FROM events WHERE board_id=?`,
			`DELETE FROM items WHERE board_id=?`,
			`DELETE FROM members WHERE board_id=?`,
			`DELETE FROM selections WHERE board_id=?`,
			`UPDATE boards SET mode='removed-demo',ownership_key=CAST(id AS TEXT),name='',kinds=NULL,event_head=0,event_floor=0 WHERE id=?`,
		} {
			if _, err := tx.ExecContext(ctx, statement, id); err != nil {
				return false, err
			}
		}
		return true, nil
	})
}
