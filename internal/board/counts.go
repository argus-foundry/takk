package board

import (
	"context"
	"database/sql"
	"encoding/json"
)

const countItemStates = `
	COUNT(*) FILTER (WHERE i.terminal=0 AND i.deferred=0 AND json_type(i.payload, '$.sent_back') IS NULL),
	COUNT(*) FILTER (WHERE i.terminal=0 AND i.deferred=1 AND json_type(i.payload, '$.sent_back') IS NULL),
	COUNT(*) FILTER (WHERE i.terminal=1),
	COUNT(*) FILTER (WHERE i.unread=1),
	COUNT(*) FILTER (WHERE i.terminal=0 AND i.deferred=0 AND json_type(i.payload, '$.sent_back') IS NULL
		AND json_type(i.payload, '$.fields.trigger_pending') IS NOT 'true'),
	COUNT(*) FILTER (WHERE i.terminal=0 AND json_type(i.payload, '$.sent_back') IS NOT NULL)`

// BoardCounts includes empty boards and produces one consistent snapshot.
func (s *Service) BoardCounts(ctx context.Context, cred Credential, ids []int64) ([]BoardCount, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) ([]BoardCount, error) {
		seen := make(map[int64]bool, len(ids))
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return nil, ErrInvalid
			}
			seen[id] = true
		}
		selection, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		args := append(s.boardArgs(a), len(ids), string(selection))
		rows, err := tx.QueryContext(ctx, `SELECT b.id,i.kind,`+countItemStates+
			` FROM boards b LEFT JOIN items i ON i.board_id=b.id WHERE 1=1`+boardAccess+
			` AND (?=0 OR b.id IN (SELECT value FROM json_each(?)))
			GROUP BY b.id,i.kind ORDER BY b.id,i.kind`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []BoardCount{}
		for rows.Next() {
			var id int64
			var kind sql.NullString
			var counts ItemCounts
			if err := rows.Scan(&id, &kind, &counts.Open, &counts.Deferred, &counts.Closed, &counts.Unread, &counts.Ready, &counts.Returned); err != nil {
				return nil, err
			}
			if len(out) == 0 || out[len(out)-1].BoardID != id {
				out = append(out, BoardCount{BoardID: id, Counts: Counts{ByKind: map[string]ItemCounts{}}})
			}
			if kind.Valid {
				out[len(out)-1].Counts.addKind(kind.String, counts)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(ids) > 0 && len(out) != len(ids) {
			return nil, ErrForbidden
		}
		return out, nil
	})
}

func (c *Counts) addKind(kind string, counts ItemCounts) {
	c.ByKind[kind] = counts
	c.Open += counts.Open
	c.Deferred += counts.Deferred
	c.Closed += counts.Closed
	c.Unread += counts.Unread
	c.Ready += counts.Ready
	c.Returned += counts.Returned
}
