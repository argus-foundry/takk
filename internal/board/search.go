package board

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 50
	maxSearchLength    = 200
)

// SearchResult is one item found by Search.
type SearchResult struct {
	ID            int64  `json:"id"`
	BoardID       int64  `json:"board_id"`
	BoardTitle    string `json:"board_title"`
	BoardArchived bool   `json:"board_archived"`
	Kind          string `json:"kind"`
	Subject       string `json:"subject"`
	State         string `json:"state"`
	Resolved      bool   `json:"resolved"`
	Deferred      bool   `json:"deferred"`
	// ExactID reports that the query named this item's number.
	ExactID bool `json:"exact_id,omitempty"`
	// SentBack reports an unresolved item a person handed back to its agent.
	SentBack bool `json:"sent_back,omitempty"`
}

// Search finds items on every board the caller can read. A query of digits,
// with an optional leading #, matches that item number first. Any query also
// matches a case-insensitive substring of the subject, body or reviewer note
// (SQLite folds ASCII letters only). Open items come before resolved ones.
func (s *Service) Search(ctx context.Context, cred Credential, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > maxSearchLength || !validText(query, maxSearchLength, true) {
		return nil, ErrInvalid
	}
	if limit == 0 {
		limit = defaultSearchLimit
	}
	if limit < 0 || limit > maxSearchLimit {
		return nil, ErrInvalid
	}
	var number int64
	if digits := strings.TrimPrefix(query, "#"); digits != "" && strings.Trim(digits, "0123456789") == "" {
		if n, err := strconv.ParseInt(digits, 10, 64); err == nil {
			number = n
		}
	}
	needle := asciiLower(query)
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, a access) ([]SearchResult, error) {
		args := append(s.boardArgs(a), number, needle, needle, needle, number, limit)
		rows, err := tx.QueryContext(ctx, `SELECT i.id,i.board_id,COALESCE(b.title,b.name),COALESCE(b.archived_at,'')<>'',
				i.kind,COALESCE(i.state,''),i.terminal,i.deferred,COALESCE(json_extract(i.payload,'$.subject'),''),
				json_type(i.payload,'$.sent_back') IS NOT NULL
			FROM items i JOIN boards b ON b.id=i.board_id WHERE 1=1`+boardAccess+`
			AND (i.id=? OR instr(lower(COALESCE(json_extract(i.payload,'$.subject'),'')),?)>0
				OR instr(lower(COALESCE(json_extract(i.payload,'$.body'),'')),?)>0
				OR instr(lower(COALESCE(json_extract(i.payload,'$.note'),'')),?)>0)
			ORDER BY i.id=? DESC,i.terminal,i.id DESC LIMIT ?`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []SearchResult{}
		for rows.Next() {
			var r SearchResult
			if err := rows.Scan(&r.ID, &r.BoardID, &r.BoardTitle, &r.BoardArchived, &r.Kind, &r.State,
				&r.Resolved, &r.Deferred, &r.Subject, &r.SentBack); err != nil {
				return nil, err
			}
			r.ExactID = number > 0 && r.ID == number
			out = append(out, r)
		}
		return out, rows.Err()
	})
}

func asciiLower(value string) string {
	out := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	if !utf8.Valid(out) {
		return value
	}
	return string(out)
}
