package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const manualMode OwnershipMode = "manual"

type boardRecord struct {
	Board
	key   string
	kinds sql.NullString
	head  int64
	floor int64
}

const boardColumns = "id,name,mode,owner,ownership_key,kinds,event_head,event_floor," +
	"COALESCE(external_key,''),COALESCE(parent_board_id,0),sort_order,COALESCE(title,name),hidden,COALESCE(archived_at,'')"

func scanBoard(row interface{ Scan(...any) error }) (boardRecord, error) {
	var b boardRecord
	var archived string
	err := row.Scan(&b.ID, &b.Name, &b.Mode, &b.Owner, &b.key, &b.kinds, &b.head, &b.floor,
		&b.ExternalKey, &b.ParentBoardID, &b.SortOrder, &b.Title, &b.Hidden, &archived)
	if err == nil && archived != "" {
		at, parseErr := time.Parse(time.RFC3339Nano, archived)
		if parseErr != nil {
			return b, parseErr
		}
		b.Archived, b.ArchivedAt = true, &at
	}
	return b, err
}

// Scope checks go through the same SQL predicate for collection and direct
// reads. Visibility applies to human credentials alongside their original scope.
// A denied membership can override a derived project/session membership.
const boardAccess = ` AND b.mode<>'removed-demo' AND b.namespace=? AND (?=0 OR b.id=?) AND
	(NOT ? OR b.hidden=0) AND
	(?='' OR b.id IN (SELECT value FROM json_each(NULLIF(?,'')))) AND (
	?='administrator' OR COALESCE(
		(SELECT allowed FROM members WHERE board_id=b.id AND principal_id=?),
		b.owner=? OR (? IN ('agent','integration') AND b.mode=? AND b.ownership_key=? AND ?<>'')
	)
)`

func (s *Service) boardArgs(a access) []any {
	key, _, _ := s.ownership(a)
	cfg := s.settings()
	return []any{cfg.Namespace, a.boardID, a.boardID, a.visibleBoardsOnly, a.browserBoards, a.browserBoards,
		a.Role, a.ID, a.ID, a.Role, cfg.Mode, key, key}
}

func (s *Service) boardFor(ctx context.Context, tx *sql.Tx, a access, id int64) (boardRecord, error) {
	args := append([]any{id}, s.boardArgs(a)...)
	b, err := scanBoard(tx.QueryRowContext(ctx, `SELECT `+boardColumns+` FROM boards b WHERE b.id=?`+boardAccess, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrForbidden
	}
	return b, err
}

func (s *Service) ownership(a access) (key, name string, err error) {
	cfg := s.settings()
	switch cfg.Mode {
	case ProjectMode:
		key, name = a.Project, a.Project
	case SessionMode:
		key, name = a.Session, a.Session
	case NamedMode:
		key, name = cfg.Name, cfg.Name
	}
	if strings.TrimSpace(key) == "" {
		err = fmt.Errorf("%w: missing registered %s context", ErrInvalid, s.settings().Mode)
	}
	return
}

func (s *Service) resolveBoard(ctx context.Context, tx *sql.Tx, a access, explicit int64) (boardRecord, error) {
	if explicit != 0 {
		if !s.settings().AllowOverride && a.boardID == 0 && a.Role == Agent {
			b, err := s.resolveBoard(ctx, tx, a, 0)
			if err != nil {
				return b, err
			}
			if b.ID != explicit {
				return boardRecord{}, ErrForbidden
			}
			return b, nil
		}
		return s.boardFor(ctx, tx, a, explicit)
	}
	if a.boardID != 0 {
		return s.boardFor(ctx, tx, a, a.boardID)
	}
	if s.settings().AllowOverride && a.Session != "" {
		var selected int64
		err := tx.QueryRowContext(ctx, `SELECT board_id FROM selections WHERE namespace=? AND principal_id=? AND session=?`, s.settings().Namespace, a.ID, a.Session).Scan(&selected)
		if err == nil {
			return s.boardFor(ctx, tx, a, selected)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return boardRecord{}, err
		}
	}
	if a.Role == Human {
		return boardRecord{}, ErrForbidden
	}
	key, name, err := s.ownership(a)
	if err != nil {
		return boardRecord{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO boards(namespace, mode, ownership_key, name, owner) VALUES(?,?,?,?,?) ON CONFLICT(namespace,mode,ownership_key) DO NOTHING`, s.settings().Namespace, s.settings().Mode, key, name, a.ID); err != nil {
		return boardRecord{}, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM boards WHERE namespace=? AND mode=? AND ownership_key=?`, s.settings().Namespace, s.settings().Mode, key).Scan(&id)
	if err != nil {
		return boardRecord{}, err
	}
	return s.boardFor(ctx, tx, a, id)
}

func (s *Service) ResolveBoard(ctx context.Context, cred Credential, explicit int64) (Board, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Board, error) {
		b, err := s.resolveBoard(ctx, tx, a, explicit)
		return b.Board, err
	})
}

func (s *Service) CreateBoard(ctx context.Context, cred Credential, name string, selectForSession bool) (Board, error) {
	return s.CreateBoardByKey(ctx, cred, name, selectForSession, "")
}

func (s *Service) CreateBoardByKey(ctx context.Context, cred Credential, name string, selectForSession bool, externalKey string) (Board, error) {
	return authorized(ctx, s, cred, GrantCreateBoard, func(tx *sql.Tx, a access) (Board, error) {
		if (!s.settings().AllowOverride && externalKey == "") || a.boardID != 0 ||
			(externalKey != "" && !a.isIntegration()) {
			return Board{}, ErrForbidden
		}
		name = strings.TrimSpace(name)
		if !validText(name, 128, true) || (externalKey != "" && !validText(externalKey, 256, true)) ||
			selectForSession && (a.Session == "" || !s.settings().AllowOverride) {
			return Board{}, ErrInvalid
		}
		var id int64
		ns := s.settings().Namespace
		key := name
		if externalKey != "" {
			err := tx.QueryRowContext(ctx, `SELECT id FROM boards WHERE namespace=? AND external_key=?`, ns, externalKey).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return Board{}, err
			}
			if id == 0 {
				unique, err := randomSecret()
				if err != nil {
					return Board{}, err
				}
				key = "\x00" + unique
			}
		}
		if id == 0 {
			err := tx.QueryRowContext(ctx, `INSERT INTO boards(namespace,mode,ownership_key,name,owner,external_key)
				VALUES(?,?,?,?,?,NULLIF(?,'')) ON CONFLICT DO NOTHING RETURNING id`, ns, manualMode, key, name, a.ID, externalKey).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return Board{}, ErrConflict
			}
			if err != nil {
				return Board{}, err
			}
		}
		b, err := s.boardFor(ctx, tx, a, id)
		if err != nil {
			return Board{}, err
		}
		if selectForSession {
			if err := s.selectBoard(ctx, tx, a, id); err != nil {
				return Board{}, err
			}
		}
		return b.Board, nil
	})
}

func (s *Service) UpdateBoard(ctx context.Context, cred Credential, id int64, patch BoardPatch) (Board, error) {
	return authorized(ctx, s, cred, GrantManageBoard, func(tx *sql.Tx, a access) (Board, error) {
		if !a.isIntegration() {
			return Board{}, ErrForbidden
		}
		record, err := s.boardFor(ctx, tx, a, id)
		if err != nil {
			return Board{}, err
		}
		b := record.Board
		if patch.Title != nil {
			b.Title = strings.TrimSpace(*patch.Title)
			if !validText(b.Title, 128, true) {
				return Board{}, ErrInvalid
			}
		}
		if patch.SortOrder != nil {
			b.SortOrder = *patch.SortOrder
		}
		if patch.Hidden != nil {
			b.Hidden = *patch.Hidden
		}
		if patch.ExternalKey != nil {
			b.ExternalKey = *patch.ExternalKey
			if b.ExternalKey != "" && !validText(b.ExternalKey, 256, true) {
				return Board{}, ErrInvalid
			}
			var duplicate bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boards WHERE namespace=? AND external_key=? AND id<>?)`,
				s.settings().Namespace, b.ExternalKey, id).Scan(&duplicate)
			if err != nil {
				return Board{}, err
			}
			if duplicate {
				return Board{}, fmt.Errorf("%w: external key already exists", ErrConflict)
			}
		}
		if patch.ParentBoardID != nil {
			b.ParentBoardID = *patch.ParentBoardID
			if b.ParentBoardID != 0 {
				if _, err := s.boardFor(ctx, tx, a, b.ParentBoardID); err != nil {
					return Board{}, fmt.Errorf("%w: parent board is unavailable", ErrInvalid)
				}
				var cycle bool
				err := tx.QueryRowContext(ctx, `WITH RECURSIVE ancestors(id) AS (
					SELECT ? UNION SELECT b.parent_board_id FROM boards b JOIN ancestors a ON a.id=b.id
					WHERE b.parent_board_id IS NOT NULL
				) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=?)`, b.ParentBoardID, id).Scan(&cycle)
				if err != nil {
					return Board{}, err
				}
				if cycle {
					return Board{}, fmt.Errorf("%w: cyclic board hierarchy", ErrInvalid)
				}
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE boards SET external_key=NULLIF(?,''),parent_board_id=NULLIF(?,0),
			sort_order=?,title=?,hidden=? WHERE id=?`, b.ExternalKey, b.ParentBoardID, b.SortOrder, b.Title, b.Hidden, id)
		return b, err
	})
}

func (s *Service) selectBoard(ctx context.Context, tx *sql.Tx, a access, id int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO selections(namespace,principal_id,session,board_id) VALUES(?,?,?,?)
		ON CONFLICT(namespace,principal_id,session) DO UPDATE SET board_id=excluded.board_id`, s.settings().Namespace, a.ID, a.Session, id)
	return err
}

func (s *Service) SelectBoard(ctx context.Context, cred Credential, id int64) error {
	_, err := authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (struct{}, error) {
		if !s.settings().AllowOverride || a.boardID != 0 || a.browserBoards != "" || a.Session == "" {
			return struct{}{}, ErrForbidden
		}
		if id == 0 {
			_, err := tx.ExecContext(ctx, `DELETE FROM selections WHERE namespace=? AND principal_id=? AND session=?`, s.settings().Namespace, a.ID, a.Session)
			return struct{}{}, err
		}
		if _, err := s.boardFor(ctx, tx, a, id); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, s.selectBoard(ctx, tx, a, id)
	})
	return err
}

func (s *Service) GetBoard(ctx context.Context, cred Credential, id int64) (Board, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (Board, error) {
		b, err := s.boardFor(ctx, tx, a, id)
		return b.Board, err
	})
}

func (s *Service) ListBoards(ctx context.Context, cred Credential, after int64, limit int) ([]Board, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) ([]Board, error) {
		args := append([]any{after}, s.boardArgs(a)...)
		rows, err := tx.QueryContext(ctx, `SELECT `+boardColumns+` FROM boards b WHERE b.id>?`+boardAccess+` ORDER BY b.id LIMIT ?`, append(args, pageLimit(limit))...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		result := []Board{}
		for rows.Next() {
			b, err := scanBoard(rows)
			if err != nil {
				return nil, err
			}
			result = append(result, b.Board)
		}
		return result, rows.Err()
	})
}

func (s *Service) SetMembership(ctx context.Context, cred Credential, id int64, principal string, allowed bool) error {
	_, err := authorized(ctx, s, cred, GrantManageBoard, func(tx *sql.Tx, a access) (struct{}, error) {
		if a.boardID != 0 {
			return struct{}{}, ErrForbidden
		}
		if _, err := s.boardFor(ctx, tx, a, id); err != nil {
			return struct{}{}, err
		}
		if _, err := readPrincipal(ctx, tx, principal); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return struct{}{}, ErrNotFound
			}
			return struct{}{}, err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO members(board_id,principal_id,allowed) VALUES(?,?,?) ON CONFLICT DO UPDATE SET allowed=excluded.allowed`, id, principal, allowed)
		return struct{}{}, err
	})
	return err
}

func (s *Service) SetBoardKinds(ctx context.Context, cred Credential, id int64, keys []string) ([]Kind, error) {
	return authorized(ctx, s, cred, GrantManageBoard, func(tx *sql.Tx, a access) ([]Kind, error) {
		if a.boardID != 0 {
			return nil, ErrForbidden
		}
		if _, err := s.boardFor(ctx, tx, a, id); err != nil {
			return nil, err
		}
		if !validKindList(keys) {
			return nil, ErrInvalid
		}
		for _, key := range keys {
			deleted, err := s.deletedKind(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			if deleted {
				return nil, fmt.Errorf("%w: kind %s was deleted in Settings > Item types", ErrInvalid, key)
			}
		}
		kinds, err := s.kindCatalog(ctx, tx, keys)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(keys)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boards SET kinds=? WHERE id=?`, string(value), id); err != nil {
			return nil, err
		}
		return kinds, nil
	})
}

// ResetBoardKinds clears a board's own kind list so it follows the default
// list again, and returns the kinds the board now offers.
func (s *Service) ResetBoardKinds(ctx context.Context, cred Credential, id int64) ([]Kind, error) {
	return authorized(ctx, s, cred, GrantManageBoard, func(tx *sql.Tx, a access) ([]Kind, error) {
		if a.boardID != 0 {
			return nil, ErrForbidden
		}
		b, err := s.boardFor(ctx, tx, a, id)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boards SET kinds=NULL WHERE id=?`, id); err != nil {
			return nil, err
		}
		b.kinds = sql.NullString{}
		keys, err := s.enabledKeys(ctx, tx, b)
		if err != nil {
			return nil, err
		}
		return s.kindCatalog(ctx, tx, keys)
	})
}

// BoardKinds is a board's configured kind list and whether it is the default.
type BoardKinds struct {
	Kinds          []string
	FollowsDefault bool
}

// BoardKindSettings returns the board's configured kinds, without deleted
// kinds, and whether the board follows the default list.
func (s *Service) BoardKindSettings(ctx context.Context, cred Credential, id int64) (BoardKinds, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) (BoardKinds, error) {
		b, err := s.boardFor(ctx, tx, a, id)
		if err != nil {
			return BoardKinds{}, err
		}
		return s.boardKinds(ctx, tx, b)
	})
}

func (s *Service) boardKinds(ctx context.Context, tx *sql.Tx, b boardRecord) (BoardKinds, error) {
	keys, err := s.configuredKeys(ctx, tx, b)
	if err != nil {
		return BoardKinds{}, err
	}
	out := BoardKinds{Kinds: make([]string, 0, len(keys)), FollowsDefault: !b.kinds.Valid}
	for _, key := range keys {
		deleted, err := s.deletedKind(ctx, tx, key)
		if err != nil {
			return BoardKinds{}, err
		}
		if !deleted {
			out.Kinds = append(out.Kinds, key)
		}
	}
	return out, nil
}

// ConfiguredKinds returns a board's own kind list, or the default list when it
// has none, including kinds that are turned off.
func (s *Service) ConfiguredKinds(ctx context.Context, cred Credential, id int64) ([]string, error) {
	settings, err := s.BoardKindSettings(ctx, cred, id)
	return settings.Kinds, err
}
