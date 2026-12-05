package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

func (c *Client) ListBoards(ctx context.Context, filter BoardListQuery) (BoardList, error) {
	q := make(url.Values)
	setNumber(q, "after_id", filter.AfterID)
	setNumber(q, "limit", int64(filter.Limit))
	return call[BoardList](ctx, c, http.MethodGet, "/boards", q, nil)
}

func (c *Client) CreateBoard(ctx context.Context, input CreateBoardRequest) (Board, error) {
	return call[Board](ctx, c, http.MethodPost, "/boards", nil, input)
}

func (c *Client) UpdateBoard(ctx context.Context, id int64, patch BoardPatch) (Board, error) {
	return call[Board](ctx, c, http.MethodPatch, boardPath(id), nil, patch)
}

// BoardCounts returns counts for all accessible boards when ids is empty.
func (c *Client) BoardCounts(ctx context.Context, ids []int64) (BoardCountsResult, error) {
	return call[BoardCountsResult](ctx, c, http.MethodPost, "/boards/counts", nil, struct {
		BoardIDs []int64 `json:"board_ids"`
	}{ids})
}

func (c *Client) ImportItems(ctx context.Context, items []ImportItem) (ImportItemsResult, error) {
	return call[ImportItemsResult](ctx, c, http.MethodPost, "/items/import", nil, struct {
		Items []ImportItem `json:"items"`
	}{items})
}

func (c *Client) ResolveBoard(ctx context.Context, id int64) (Board, error) {
	return call[Board](ctx, c, http.MethodPost, "/boards/resolve", nil, BoardSelection{id})
}

func (c *Client) SelectBoard(ctx context.Context, id int64) error {
	_, err := call[struct{}](ctx, c, http.MethodPut, "/boards/selection", nil, BoardSelection{id})
	return err
}

// ArchiveBoard removes a board from Decide's rail and keeps its items and
// history. Only humans and administrators may archive.
func (c *Client) ArchiveBoard(ctx context.Context, id int64) (Board, error) {
	return call[Board](ctx, c, http.MethodPost, boardPath(id)+"/archive", nil, struct{}{})
}

// UnarchiveBoard returns an archived board to Decide's rail.
func (c *Client) UnarchiveBoard(ctx context.Context, id int64) (Board, error) {
	return call[Board](ctx, c, http.MethodPost, boardPath(id)+"/unarchive", nil, struct{}{})
}

func (c *Client) GetBoard(ctx context.Context, id int64) (Board, error) {
	return call[Board](ctx, c, http.MethodGet, boardPath(id), nil, nil)
}

func (c *Client) GetBoardSettings(ctx context.Context, id int64) (BoardSettings, error) {
	return call[BoardSettings](ctx, c, http.MethodGet, boardPath(id)+"/settings", nil, nil)
}

// SetBoardSettings gives the board its own kind list. Only Kinds is sent, so
// writing back a value read from GetBoardSettings pins the board to that list;
// use ResetBoardKinds to follow the installation default again.
func (c *Client) SetBoardSettings(ctx context.Context, id int64, input BoardSettings) (BoardSettings, error) {
	body := struct {
		Kinds []string `json:"kinds"`
	}{Kinds: input.Kinds}
	if body.Kinds == nil {
		body.Kinds = []string{}
	}
	return call[BoardSettings](ctx, c, http.MethodPatch, boardPath(id)+"/settings", nil, body)
}

// ResetBoardKinds removes the board's own kind list so it follows the
// installation default list, which includes kinds added later in Settings. The
// result has FollowsDefault set and Kinds listing the kinds now offered.
func (c *Client) ResetBoardKinds(ctx context.Context, id int64) (BoardSettings, error) {
	return call[BoardSettings](ctx, c, http.MethodPatch, boardPath(id)+"/settings", nil, struct {
		FollowsDefault bool `json:"follows_default"`
	}{true})
}

func (c *Client) SetMembership(ctx context.Context, id int64, principal string, allowed bool) error {
	_, err := call[struct{}](ctx, c, http.MethodPut, boardPath(id)+"/members/"+pathSegment(principal), nil, Membership{allowed})
	return err
}

func (c *Client) ListKinds(ctx context.Context, id int64) (KindList, error) {
	return call[KindList](ctx, c, http.MethodGet, boardPath(id)+"/kinds", nil, nil)
}

func (c *Client) PublishKind(ctx context.Context, input Kind) (Kind, error) {
	return call[Kind](ctx, c, http.MethodPost, "/kinds", nil, input)
}

// ListItems lists items in ascending ID order by default. With OrderRecentTerminal,
// pass NextPageCursor back as PageCursor with the same board, Kind, ExcludeKind,
// and State to advance. Counts are unavailable in that order. Cursor always
// refers to the board's event stream.
func (c *Client) ListItems(ctx context.Context, id int64, filter ListFilter) (Snapshot, error) {
	q := make(url.Values)
	setString(q, "kind", filter.Kind)
	setString(q, "state", filter.State)
	setString(q, "order", filter.Order)
	setString(q, "exclude_kind", filter.ExcludeKind)
	setString(q, "page_cursor", filter.PageCursor)
	setNumber(q, "after_id", filter.AfterID)
	setNumber(q, "limit", int64(filter.Limit))
	q.Set("include_closed", strconv.FormatBool(filter.IncludeClosed))
	q.Set("include_deferred", strconv.FormatBool(filter.IncludeDeferred))
	q.Set("include_definitions", strconv.FormatBool(filter.IncludeDefinitions))
	return call[Snapshot](ctx, c, http.MethodGet, boardPath(id)+"/items", q, nil)
}

func (c *Client) PostItem(ctx context.Context, id int64, input PostInput) (Item, error) {
	return call[Item](ctx, c, http.MethodPost, boardPath(id)+"/items", nil, input)
}

func (c *Client) GetItem(ctx context.Context, id int64) (Item, error) {
	return call[Item](ctx, c, http.MethodGet, itemPath(id), nil, nil)
}

func (c *Client) UpdateItem(ctx context.Context, id int64, input UpdateItemRequest) (Item, error) {
	return call[Item](ctx, c, http.MethodPatch, itemPath(id), nil, input)
}

func (c *Client) SetAttention(ctx context.Context, id int64, input AttentionRequest) (Item, error) {
	return call[Item](ctx, c, http.MethodPatch, itemPath(id)+"/attention", nil, input)
}

func (c *Client) GetItemKind(ctx context.Context, id int64) (Kind, error) {
	return call[Kind](ctx, c, http.MethodGet, itemPath(id)+"/kind", nil, nil)
}

func (c *Client) MigrateItem(ctx context.Context, id int64, input MigrateItemRequest) (Item, error) {
	return call[Item](ctx, c, http.MethodPost, itemPath(id)+"/migration", nil, input)
}

func (c *Client) Respond(ctx context.Context, id int64, actions []Response) (ResponsesResult, error) {
	return call[ResponsesResult](ctx, c, http.MethodPost, boardPath(id)+"/responses", nil, ResponsesRequest{Actions: actions})
}

// RespondAsHuman submits actions using a registered human's permissions and receipt identity.
func (c *Client) RespondAsHuman(ctx context.Context, id int64, humanPrincipalID string, actions []Response) (ResponsesResult, error) {
	if humanPrincipalID == "" {
		return ResponsesResult{}, errors.New("a human principal ID is required to relay responses")
	}
	return call[ResponsesResult](ctx, c, http.MethodPost, boardPath(id)+"/responses", nil,
		ResponsesRequest{Actions: actions, AsHuman: humanPrincipalID})
}

func (c *Client) GetReceipt(ctx context.Context, id int64, actionID, author string) (Receipt, error) {
	q := make(url.Values)
	setString(q, "author", author)
	return call[Receipt](ctx, c, http.MethodGet, boardPath(id)+"/receipts/"+pathSegment(actionID), q, nil)
}

// Events optionally long-polls for newer events until Wait or ctx expires.
func (c *Client) Events(ctx context.Context, filter EventsQuery) (EventPage, error) {
	q := make(url.Values)
	setNumber(q, "board_id", filter.BoardID)
	setNumber(q, "limit", int64(filter.Limit))
	setNumber(q, "wait_ms", filter.Wait.Milliseconds())
	setString(q, "cursor", filter.Cursor)
	return call[EventPage](ctx, c, http.MethodGet, "/events", q, nil)
}

// EventsHead captures the current stream position without replaying events.
// Capture it before fetching a fresh snapshot, then pass it to Events with the
// same BoardID to receive subsequent changes.
func (c *Client) EventsHead(ctx context.Context, filter EventsHeadQuery) (EventsHeadResult, error) {
	q := make(url.Values)
	setNumber(q, "board_id", filter.BoardID)
	return call[EventsHeadResult](ctx, c, http.MethodGet, "/events/head", q, nil)
}

func (c *Client) Inbox(ctx context.Context, filter InboxQuery) (InboxResult, error) {
	q := make(url.Values)
	setNumber(q, "board_id", filter.BoardID)
	setNumber(q, "limit", int64(filter.Limit))
	return call[InboxResult](ctx, c, http.MethodGet, "/inbox", q, nil)
}

func (c *Client) AcknowledgeInbox(ctx context.Context, input AckInboxRequest) (AckInboxResult, error) {
	return call[AckInboxResult](ctx, c, http.MethodPost, "/inbox/ack", nil, input)
}

func (c *Client) SetWakeClaim(ctx context.Context, input WakeClaimRequest) (WakeClaimResult, error) {
	return call[WakeClaimResult](ctx, c, http.MethodPost, "/inbox/wake-claim", nil, input)
}

func (c *Client) CreateAgentSession(ctx context.Context, input AgentSessionRequest) (AgentSession, error) {
	return call[AgentSession](ctx, c, http.MethodPost, "/agent-sessions", nil, input)
}

func (c *Client) CreateHumanTicket(ctx context.Context, input HumanTicketRequest) (HumanTicket, error) {
	return call[HumanTicket](ctx, c, http.MethodPost, "/human-tickets", nil, input)
}

// ExchangeHumanTicket obtains a human session and stores its cookie in the
// cookie jar of the HTTP client passed to New.
func (c *Client) ExchangeHumanTicket(ctx context.Context, ticket string) (HumanSession, error) {
	return call[HumanSession](ctx, c, http.MethodPost, "/human-sessions", nil, HumanTicket{ticket})
}

func (c *Client) CurrentHumanSession(ctx context.Context) (HumanSession, error) {
	return call[HumanSession](ctx, c, http.MethodGet, "/human-sessions/current", nil, nil)
}

// CreateDomainHandoff transfers a local human session to the verified domain
// on standalone servers that enable this route.
func (c *Client) CreateDomainHandoff(ctx context.Context) (DomainHandoff, error) {
	return call[DomainHandoff](ctx, c, http.MethodPost, "/human-sessions/domain-handoff", nil, nil)
}

// GetServerSettings reads standalone or embedded server settings using the owner's human session.
func (c *Client) GetServerSettings(ctx context.Context) (SettingsView, error) {
	return call[SettingsView](ctx, c, http.MethodGet, "/settings", nil, nil)
}

// UpdateServerSettings patches standalone or embedded server settings using the owner's human session.
func (c *Client) UpdateServerSettings(ctx context.Context, changes SettingsChanges) (SettingsView, error) {
	return call[SettingsView](ctx, c, http.MethodPatch, "/settings", nil, changes)
}

// ListKindSettings lists the installation's kinds for the Settings page using
// the owner's human session.
func (c *Client) ListKindSettings(ctx context.Context) (KindSettingList, error) {
	return call[KindSettingList](ctx, c, http.MethodGet, "/settings/kinds", nil, nil)
}

// CreateKindSetting adds a kind the owner manages in Settings.
func (c *Client) CreateKindSetting(ctx context.Context, draft KindDraft) (KindSetting, error) {
	return call[KindSetting](ctx, c, http.MethodPost, "/settings/kinds", nil, draft)
}

// UpdateKindSetting changes a kind's guidance, resets a built-in kind's
// guidance, or turns a kind on or off.
func (c *Client) UpdateKindSetting(ctx context.Context, key string, change KindChange) (KindSetting, error) {
	return call[KindSetting](ctx, c, http.MethodPatch, "/settings/kinds/"+key, nil, change)
}

// DeleteKindSetting deletes a kind created in Settings.
func (c *Client) DeleteKindSetting(ctx context.Context, key string) error {
	_, err := call[struct{}](ctx, c, http.MethodDelete, "/settings/kinds/"+key, nil, nil)
	return err
}
