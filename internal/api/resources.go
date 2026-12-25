package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/argus-foundry/takk/internal/board"
)

func (s server) listBoards(r request) {
	q := r.query()
	after := q.number("after_id", 0, 0, math.MaxInt64)
	limit := int(q.number("limit", 50, 1, 100))
	if !q.valid(r.ResponseWriter) {
		return
	}
	boards, err := s.service.ListBoards(r.Context(), r.cred, after, limit)
	var next int64
	if len(boards) == limit {
		next = boards[len(boards)-1].ID
	}
	reply(r.ResponseWriter, http.StatusOK, struct {
		Boards []board.Board `json:"boards"`
		NextID int64         `json:"next_id,omitempty"`
	}{boards, next}, err)
}

func (s server) createBoard(r request) {
	var input struct {
		Name        string `json:"name"`
		Select      bool   `json:"select_for_session"`
		ExternalKey string `json:"external_key"`
	}
	if !r.read(&input) {
		return
	}
	b, err := s.service.CreateBoardByKey(r.Context(), r.cred, input.Name, input.Select, input.ExternalKey)
	reply(r.ResponseWriter, http.StatusCreated, b, err)
}

func (s server) updateBoard(r request) {
	var input board.BoardPatch
	if !r.read(&input) {
		return
	}
	updated, err := s.service.UpdateBoard(r.Context(), r.cred, r.id, input)
	reply(r.ResponseWriter, http.StatusOK, updated, err)
}

func (s server) boardCounts(r request) {
	var input struct {
		BoardIDs []int64 `json:"board_ids"`
	}
	if !r.read(&input) {
		return
	}
	counts, err := s.service.BoardCounts(r.Context(), r.cred, input.BoardIDs)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Boards []board.BoardCount `json:"boards"`
	}{counts}, err)
}

func (s server) importItems(r request) {
	var input struct {
		Items []board.ImportItem `json:"items"`
	}
	if !r.read(&input) {
		return
	}
	items, err := s.service.ImportItems(r.Context(), r.cred, input.Items)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Items []board.Item `json:"items"`
	}{items}, err)
}

func (s server) resolveBoard(r request) {
	var input struct {
		BoardID int64 `json:"board_id"`
	}
	if !r.read(&input) {
		return
	}
	if input.BoardID < 0 {
		fail(r.ResponseWriter, board.ErrInvalid)
		return
	}
	b, err := s.service.ResolveBoard(r.Context(), r.cred, input.BoardID)
	reply(r.ResponseWriter, http.StatusOK, b, err)
}

func (s server) selectBoard(r request) {
	var input struct {
		BoardID *int64 `json:"board_id"`
	}
	if !r.read(&input) {
		return
	}
	if input.BoardID == nil || *input.BoardID < 0 {
		fail(r.ResponseWriter, board.ErrInvalid)
		return
	}
	reply(r.ResponseWriter, http.StatusNoContent, nil, s.service.SelectBoard(r.Context(), r.cred, *input.BoardID))
}

func (s server) archiveBoard(r request) {
	b, err := s.service.ArchiveBoard(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, b, err)
}

func (s server) unarchiveBoard(r request) {
	b, err := s.service.UnarchiveBoard(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, b, err)
}

func (s server) getBoard(r request) {
	b, err := s.service.GetBoard(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, b, err)
}

type settings struct {
	Kinds          []string `json:"kinds"`
	FollowsDefault bool     `json:"follows_default"`
}

func enabledSettings(kinds []board.Kind) settings {
	out := settings{Kinds: make([]string, 0, len(kinds))}
	for _, kind := range kinds {
		out.Kinds = append(out.Kinds, kind.Key)
	}
	return out
}

type settingsPatch struct {
	Kinds          *[]string `json:"kinds"`
	FollowsDefault *bool     `json:"follows_default"`
}

func (s server) boardSettings(r request) {
	view, err := s.service.BoardKindSettings(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, settings{Kinds: view.Kinds, FollowsDefault: view.FollowsDefault}, err)
}

// setBoardKinds pins the board to an explicit list ({"kinds": [...]}) or
// returns it to the default list ({"follows_default": true}). Exactly one must
// be given: a null or missing list is ambiguous, so it is refused.
func (s server) setBoardKinds(r request) {
	var input settingsPatch
	if !r.read(&input) {
		return
	}
	reset := input.FollowsDefault != nil && *input.FollowsDefault
	if reset == (input.Kinds != nil) {
		fail(r.ResponseWriter, fmt.Errorf("%w: send either kinds or follows_default true", board.ErrInvalid))
		return
	}
	var kinds []board.Kind
	var err error
	if reset {
		kinds, err = s.service.ResetBoardKinds(r.Context(), r.cred, r.id)
	} else {
		kinds, err = s.service.SetBoardKinds(r.Context(), r.cred, r.id, *input.Kinds)
	}
	out := enabledSettings(kinds)
	out.FollowsDefault = reset
	reply(r.ResponseWriter, http.StatusOK, out, err)
}

func (s server) setMembership(r request) {
	var input struct {
		Allowed *bool `json:"allowed"`
	}
	if !r.read(&input) {
		return
	}
	if input.Allowed == nil {
		fail(r.ResponseWriter, board.ErrInvalid)
		return
	}
	reply(r.ResponseWriter, http.StatusNoContent, nil, s.service.SetMembership(r.Context(), r.cred, r.id, r.PathValue("principal"), *input.Allowed))
}

type kindList struct {
	Kinds []board.Kind `json:"kinds"`
}

func (s server) kinds(r request) {
	kinds, err := s.service.Kinds(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, kindList{kinds}, err)
}

func (s server) publishKind(r request) {
	var input board.Kind
	if !r.read(&input) {
		return
	}
	kind, err := s.service.PublishKind(r.Context(), r.cred, input)
	reply(r.ResponseWriter, http.StatusCreated, kind, err)
}

func (s server) listItems(r request) {
	q := r.query()
	filter := board.ListFilter{
		Kind: q.get("kind"), State: q.get("state"), IncludeClosed: q.flag("include_closed"),
		IncludeDeferred: q.flag("include_deferred"), IncludeDefinitions: q.flag("include_definitions"),
		IncludeComments: q.flag("include_comments"),
		AfterID:         q.number("after_id", 0, 0, math.MaxInt64), Limit: int(q.number("limit", 50, 1, 100)),
		Order: q.get("order"), ExcludeKind: q.get("exclude_kind"), PageCursor: q.get("page_cursor"),
	}
	if !q.valid(r.ResponseWriter) {
		return
	}
	view, err := s.service.List(r.Context(), r.cred, r.id, filter)
	if filter.Order == board.OrderRecentTerminal {
		reply(r.ResponseWriter, http.StatusOK, struct {
			Items          []board.Item `json:"items"`
			Cursor         string       `json:"cursor"`
			NextPageCursor string       `json:"next_page_cursor,omitempty"`
			Definitions    []board.Kind `json:"definitions,omitempty"`
		}{view.Items, view.Cursor, view.NextPageCursor, view.Definitions}, err)
		return
	}
	reply(r.ResponseWriter, http.StatusOK, view, err)
}

func (s server) postItem(r request) {
	var input board.PostInput
	if !r.read(&input) {
		return
	}
	item, err := s.service.Post(r.Context(), r.cred, r.id, input)
	reply(r.ResponseWriter, http.StatusCreated, item, err)
}

func (s server) getItem(r request) {
	item, err := s.service.GetItem(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, item, err)
}

// itemChange returns the latest authored comparison under the item read rules.
func (s server) itemChange(r request) {
	change, err := s.service.ItemChange(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, change, err)
}

func (s server) itemKind(r request) {
	kind, err := s.service.ItemKind(r.Context(), r.cred, r.id)
	reply(r.ResponseWriter, http.StatusOK, kind, err)
}

func (s server) updateItem(r request) {
	var input struct {
		Expected int64 `json:"expected_revision"`
		board.UpdateInput
	}
	if !r.read(&input) {
		return
	}
	item, err := s.service.Update(r.Context(), r.cred, r.id, input.Expected, input.UpdateInput)
	reply(r.ResponseWriter, http.StatusOK, item, err)
}

func (s server) migrateItem(r request) {
	var input struct {
		Expected int64                      `json:"expected_revision"`
		Version  int                        `json:"kind_version"`
		Fields   map[string]json.RawMessage `json:"fields"`
	}
	if !r.read(&input) {
		return
	}
	item, err := s.service.MigrateItem(r.Context(), r.cred, r.id, input.Expected, input.Version, input.Fields)
	reply(r.ResponseWriter, http.StatusOK, item, err)
}

func (s server) setAttention(r request) {
	var input struct {
		Expected int64  `json:"expected_revision"`
		Read     *bool  `json:"read"`
		Deferred *bool  `json:"deferred"`
		AsHuman  string `json:"as_human"`
	}
	if !r.read(&input) {
		return
	}
	switch {
	case input.Read != nil && input.Deferred == nil:
		item, err := s.service.SetReadAs(r.Context(), r.cred, r.id, input.Expected, *input.Read, input.AsHuman)
		reply(r.ResponseWriter, http.StatusOK, item, err)
	case input.Deferred != nil && input.Read == nil:
		item, err := s.service.DeferAs(r.Context(), r.cred, r.id, input.Expected, *input.Deferred, input.AsHuman)
		reply(r.ResponseWriter, http.StatusOK, item, err)
	default:
		fail(r.ResponseWriter, board.ErrInvalid)
	}
}

func (s server) respond(r request) {
	var input struct {
		Actions []board.Response `json:"actions"`
		AsHuman string           `json:"as_human"`
	}
	if !r.read(&input) {
		return
	}
	results, err := s.service.RespondAs(r.Context(), r.cred, r.id, input.Actions, input.AsHuman)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Results []board.ResponseResult `json:"results"`
	}{results}, err)
}

func (s server) receipt(r request) {
	q := r.query()
	author := q.get("author")
	if !q.valid(r.ResponseWriter) {
		return
	}
	receipt, err := s.service.GetReceipt(r.Context(), r.cred, r.id, author, r.PathValue("action"))
	reply(r.ResponseWriter, http.StatusOK, receipt, err)
}

func (s server) events(r request) {
	q := r.query()
	id := q.number("board_id", 0, 1, math.MaxInt64)
	cursor := q.get("cursor")
	limit := int(q.number("limit", 50, 1, 100))
	wait := time.Duration(q.number("wait_ms", 0, 0, 30_000)) * time.Millisecond
	if !q.valid(r.ResponseWriter) {
		return
	}
	page, err := s.service.WaitEvents(r.Context(), r.cred, id, cursor, limit, wait)
	reply(r.ResponseWriter, http.StatusOK, page, err)
}

func (s server) eventsHead(r request) {
	q := r.query()
	id := q.number("board_id", 0, 1, math.MaxInt64)
	if !q.valid(r.ResponseWriter) {
		return
	}
	cursor, err := s.service.EventsHead(r.Context(), r.cred, id)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Cursor string `json:"cursor"`
	}{cursor}, err)
}

func (s server) inbox(r request) {
	q := r.query()
	id := q.number("board_id", 0, 1, math.MaxInt64)
	limit := int(q.number("limit", 50, 1, 100))
	if !q.valid(r.ResponseWriter) {
		return
	}
	notices, err := s.service.Inbox(r.Context(), r.cred, id, limit)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Notices []board.Notice `json:"notices"`
	}{notices}, err)
}

func (s server) ackInbox(r request) {
	var input struct {
		BoardID   int64   `json:"board_id"`
		NoticeIDs []int64 `json:"notice_ids"`
	}
	if !r.read(&input) {
		return
	}
	n, err := s.service.Acknowledge(r.Context(), r.cred, input.BoardID, input.NoticeIDs)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Acknowledged int `json:"acknowledged"`
	}{n}, err)
}

func (s server) wakeClaim(r request) {
	var input struct {
		BoardID   int64   `json:"board_id"`
		NoticeIDs []int64 `json:"notice_ids"`
		Claim     string  `json:"claim"`
		Release   bool    `json:"release"`
	}
	if !r.read(&input) {
		return
	}
	n, err := s.service.SetWakeClaim(r.Context(), r.cred, input.BoardID, input.NoticeIDs, input.Claim, input.Release)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Changed int `json:"changed"`
	}{n}, err)
}

func (s server) agentSession(r request) {
	var input struct {
		BoardID     int64  `json:"board_id"`
		PrincipalID string `json:"principal_id"`
		TTLSeconds  int    `json:"ttl_seconds"`
	}
	if !r.read(&input) {
		return
	}
	if input.TTLSeconds < 1 || input.TTLSeconds > 86400 {
		fail(r.ResponseWriter, board.ErrInvalid)
		return
	}
	issued, err := s.service.IssueAgentSession(r.Context(), r.cred, input.PrincipalID, input.BoardID, time.Now().Add(time.Duration(input.TTLSeconds)*time.Second))
	reply(r.ResponseWriter, http.StatusCreated, struct {
		Token     string    `json:"token"`
		TokenID   string    `json:"token_id"`
		ExpiresAt time.Time `json:"expires_at"`
	}{issued.Secret, issued.ID, issued.ExpiresAt}, err)
}

// search finds items by number or text across every board the caller can read.
func (s server) search(r request) {
	q := r.query()
	text := q.get("q")
	limit := int(q.number("limit", 0, 0, 50))
	if !q.valid(r.ResponseWriter) {
		return
	}
	results, err := s.service.Search(r.Context(), r.cred, text, limit)
	reply(r.ResponseWriter, http.StatusOK, struct {
		Results []board.SearchResult `json:"results"`
	}{results}, err)
}
