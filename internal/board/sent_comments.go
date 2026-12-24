package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
)

// maxSentComments bounds the comments returned for one item.
const maxSentComments = 10

// sentComments returns one principal's comments on the unresolved items, oldest
// first. Imported history is included.
func sentComments(ctx context.Context, tx *sql.Tx, boardID int64, principalID string, items []Item) ([]SentComment, error) {
	var open []int64
	for _, i := range items {
		if !i.Terminal {
			open = append(open, i.ID)
		}
	}
	if len(open) == 0 {
		return nil, nil
	}
	ids, err := json.Marshal(open)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `WITH matches AS (
			SELECT payload,rowid AS position,1 AS source FROM receipts WHERE board_id=? AND actor_id=?
			UNION ALL SELECT payload,rowid,0 FROM imported_receipts WHERE board_id=? AND actor_id=?
		) SELECT payload FROM matches
		WHERE json_extract(payload,'$.result')='commented'
			AND json_extract(payload,'$.item.id') IN (SELECT value FROM json_each(?))
		ORDER BY source DESC,position DESC`, boardID, principalID, boardID, principalID, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SentComment
	count := make(map[int64]int)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var receipt Receipt
		if err := json.Unmarshal([]byte(raw), &receipt); err != nil {
			return nil, err
		}
		if count[receipt.Item.ID] == maxSentComments {
			continue
		}
		count[receipt.Item.ID]++
		out = append(out, SentComment{ItemID: receipt.Item.ID, ActionID: receipt.ActionID, PrincipalID: principalID,
			Note: receipt.Note, Annotations: receipt.Annotations, At: receipt.At})
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(out)
	for n := range out {
		images, err := receiptImages(ctx, tx, boardID, principalID, out[n].ActionID)
		if err != nil {
			return nil, err
		}
		for _, image := range images {
			out[n].AttachmentIDs = append(out[n].AttachmentIDs, image.ID)
		}
	}
	return out, nil
}
