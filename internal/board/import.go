package board

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// ImportItem carries a historical snapshot and any receipts produced for it.
type ImportItem struct {
	Item
	Receipts []ImportReceipt `json:"receipts,omitempty"`
}

type ImportReceipt struct {
	Receipt
	// Fingerprint preserves the source digest where one is available.
	Fingerprint []byte `json:"fingerprint,omitempty"`
}

// ImportItems commits a batch without emitting operational events or notices.
func (s *Service) ImportItems(ctx context.Context, cred Credential, inputs []ImportItem) ([]Item, error) {
	return authorized(ctx, s, cred, 0, func(tx *sql.Tx, a access) ([]Item, error) {
		if a.Role != Administrator {
			return nil, ErrForbidden
		}
		if len(inputs) == 0 || len(inputs) > 100 {
			return nil, ErrInvalid
		}
		out := make([]Item, 0, len(inputs))
		inserted := make(map[int64]Kind, len(inputs))
		for _, input := range inputs {
			i, kind, created, err := s.importItem(ctx, tx, a, input)
			if err != nil {
				return nil, fmt.Errorf("import item %d: %w", input.ID, err)
			}
			if created {
				inserted[i.ID] = kind
			}
			out = append(out, i)
		}
		for _, i := range out {
			kind, ok := inserted[i.ID]
			if !ok {
				continue
			}
			// Validate references after all item IDs in the batch exist.
			if err := s.validateFields(ctx, tx, kind, i.BoardID, i.Fields); err != nil {
				return nil, fmt.Errorf("import item %d: %w", i.ID, err)
			}
			delete(inserted, i.ID)
		}
		return out, nil
	})
}

func (s *Service) importItem(ctx context.Context, tx *sql.Tx, a access, input ImportItem) (Item, Kind, bool, error) {
	i := input.Item
	if i.ID <= 0 || i.ID == math.MaxInt64 || i.BoardID <= 0 {
		return Item{}, Kind{}, false, ErrInvalid
	}
	if _, err := s.boardFor(ctx, tx, a, i.BoardID); err != nil {
		return Item{}, Kind{}, false, err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return Item{}, Kind{}, false, err
	}
	fingerprint := sha256.Sum256(raw)
	// An import carries no comparison, so it cannot claim one. A closed item has no stale answer.
	i.ChangeRevision, i.ChangeUnread, i.ChangeAfterRead = 0, false, false
	i.ChangeRedacted, i.RedactedThroughRevision = false, 0
	if i.Terminal {
		i.PriorAnswer = nil
	}
	var previous []byte
	var boardID int64
	err = tx.QueryRowContext(ctx, `SELECT board_id,import_fingerprint FROM items WHERE id=?`, i.ID).Scan(&boardID, &previous)
	if err == nil {
		if boardID != i.BoardID || !bytes.Equal(previous, fingerprint[:]) {
			return Item{}, Kind{}, false, ErrConflict
		}
		current, err := readItem(ctx, tx, i.BoardID, i.ID)
		return current, Kind{}, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Item{}, Kind{}, false, err
	}
	var retired bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM retired_item_ids WHERE id=?)`, i.ID).Scan(&retired); err != nil {
		return Item{}, Kind{}, false, err
	}
	if retired {
		return Item{}, Kind{}, false, ErrConflict
	}
	if i.KindVersion <= 0 || i.CreatedAt.IsZero() || i.UpdatedAt.Before(i.CreatedAt) ||
		i.Revision < 0 || i.StorageGeneration < 0 ||
		(i.ResolvedByRole != "" && (!i.Terminal || !validRole(i.ResolvedByRole))) ||
		!validItemContent(i.Subject, i.Body) {
		return Item{}, Kind{}, false, ErrInvalid
	}
	// The database upgrade runs once, so an open action imported later moves here.
	if i.Kind == "action" && i.KindVersion == 1 && !i.Terminal {
		i.KindVersion = 2
	}
	if i.Kind == "todo" && i.KindVersion < 4 && i.State == "open" {
		i.KindVersion = 4
	}
	if i.SentBack != nil {
		i.DeferredAt = nil
	}
	kind, err := s.loadKind(ctx, tx, i.Kind, i.KindVersion)
	if err != nil {
		return Item{}, Kind{}, false, err
	}
	state, ok := kind.state(i.State)
	if !ok || state.Terminal != i.Terminal || state.AwaitsAgent != (i.SentBack != nil) {
		return Item{}, Kind{}, false, fmt.Errorf("%w: state does not match kind version", ErrInvalid)
	}
	if i.Revision == 0 {
		i.Revision = 1
	}
	if i.Assignee == "" {
		i.Assignee = a.ID
	}
	if i.Author == "" {
		i.Author = a.ID
	}
	if i.UpdatedBy == "" {
		i.UpdatedBy = i.Author
	}
	if i.AuthorPrincipal == "" {
		i.AuthorPrincipal = a.ID
	}
	if i.UpdatedByPrincipal == "" {
		i.UpdatedByPrincipal = i.AuthorPrincipal
	}
	if _, err := readPrincipal(ctx, tx, i.Assignee); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = fmt.Errorf("%w: unknown assignee", ErrInvalid)
		}
		return Item{}, Kind{}, false, err
	}
	setAttention(&i, kind)
	raw, err = json.Marshal(i)
	if err != nil {
		return Item{}, Kind{}, false, err
	}
	// The insertion trigger advances the allocation sequence for imported IDs.
	_, err = tx.ExecContext(ctx, `INSERT INTO items(id,board_id,kind,kind_version,revision,payload,import_fingerprint)
		VALUES(?,?,?,?,?,?,?)`, i.ID, i.BoardID, i.Kind, i.KindVersion, i.Revision, string(raw), fingerprint[:])
	if err != nil {
		return Item{}, Kind{}, false, err
	}
	for _, receipt := range input.Receipts {
		if err := insertImportedReceipt(ctx, tx, i, receipt); err != nil {
			return Item{}, Kind{}, false, err
		}
	}
	return i, kind, true, nil
}

func insertImportedReceipt(ctx context.Context, tx *sql.Tx, item Item, input ImportReceipt) error {
	r := input.Receipt
	if !identifier.MatchString(r.ActionID) || !identifier.MatchString(r.PrincipalID) || r.At.IsZero() ||
		(r.Item.ID != 0 && r.Item.ID != item.ID) || (r.Item.BoardID != 0 && r.Item.BoardID != item.BoardID) {
		return fmt.Errorf("%w: invalid historical receipt", ErrInvalid)
	}
	if r.Item.ID == 0 {
		r.Item = item
	} else {
		r.Item.BoardID = item.BoardID
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO imported_receipts(board_id,actor_id,action_id,recipient,fingerprint,payload)
		SELECT ?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM receipts WHERE board_id=? AND actor_id=? AND action_id=?)
		ON CONFLICT DO NOTHING`, item.BoardID, r.PrincipalID, r.ActionID, item.Assignee, input.Fingerprint, string(raw),
		item.BoardID, r.PrincipalID, r.ActionID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("%w: receipt %s already exists", ErrConflict, r.ActionID)
	}
	return err
}
