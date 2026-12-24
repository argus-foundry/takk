package client

import (
	"encoding/json"
	"time"

	"github.com/argus-foundry/takk/internal/api"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
)

// These types describe the board resources exchanged over REST.
type (
	Board             = board.Board
	BoardPatch        = board.BoardPatch
	BoardCount        = board.BoardCount
	ImportItem        = board.ImportItem
	ImportReceipt     = board.ImportReceipt
	OwnershipMode     = board.OwnershipMode
	Item              = board.Item
	PostInput         = board.PostInput
	UpdateInput       = board.UpdateInput
	ItemCounts        = board.ItemCounts
	SentBack          = board.SentBack
	Counts            = board.Counts
	Snapshot          = board.Snapshot
	Role              = board.Role
	FieldType         = board.FieldType
	Field             = board.Field
	State             = board.State
	Feedback          = board.Feedback
	Transition        = board.Transition
	Kind              = board.Kind
	Option            = board.Option
	Options           = board.Options
	Response          = board.Response
	ResponseResult    = board.ResponseResult
	Receipt           = board.Receipt
	Annotation        = board.Annotation
	AnnotationOutcome = board.AnnotationOutcome
	Event             = board.Event
	EventPage         = board.EventPage
	ReceiptRef        = board.ReceiptRef
	Notice            = board.Notice
	HumanSession      = board.HumanSession
	ReturnLink        = board.ReturnLink
	SettingsView      = api.SettingsView
	KindSetting       = board.KindSetting
	KindSettingList   = api.KindSettingList
	KindDraft         = board.KindDraft
	KindChange        = api.KindChange
	KindOrigin        = board.KindOrigin
	SettingField      = config.SettingField
	SettingOption     = config.SettingOption
)

// ListFilter controls board item selection and pagination. Set Order to
// OrderRecentTerminal for finished history in descending finish-time and ID order.
type ListFilter = board.ListFilter

// OrderRecentTerminal limits ListItems to finished items.
const OrderRecentTerminal = board.OrderRecentTerminal

const (
	ProjectMode        = board.ProjectMode
	SessionMode        = board.SessionMode
	NamedMode          = board.NamedMode
	Administrator      = board.Administrator
	Integration        = board.Integration
	Agent              = board.Agent
	Human              = board.Human
	FieldText          = board.FieldText
	FieldBoolean       = board.FieldBoolean
	FieldTime          = board.FieldTime
	FieldEnum          = board.FieldEnum
	FieldReference     = board.FieldReference
	FieldOptions       = board.FieldOptions
	FieldJSON          = board.FieldJSON
	FeedbackSilent     = board.FeedbackSilent
	FeedbackComment    = board.FeedbackComment
	FeedbackAnswer     = board.FeedbackAnswer
	FeedbackTransition = board.FeedbackTransition
)

type BoardListQuery struct {
	AfterID int64
	Limit   int
}

type BoardList struct {
	Boards []Board `json:"boards"`
	NextID int64   `json:"next_id,omitempty"`
}

type CreateBoardRequest struct {
	Name        string `json:"name"`
	Select      bool   `json:"select_for_session"`
	ExternalKey string `json:"external_key,omitempty"`
}

type BoardCountsResult struct {
	Boards []BoardCount `json:"boards"`
}

type ImportItemsResult struct {
	Items []Item `json:"items"`
}

type BoardSelection struct {
	BoardID int64 `json:"board_id"`
}

// BoardSettings is a board's kind settings. Kinds is the configured list,
// including kinds the owner turned off. FollowsDefault is true when the board
// has no list of its own and uses the installation default list.
type BoardSettings struct {
	Kinds          []string `json:"kinds"`
	FollowsDefault bool     `json:"follows_default"`
}

type Membership struct {
	Allowed bool `json:"allowed"`
}

type KindList struct {
	Kinds []Kind `json:"kinds"`
}

type UpdateItemRequest struct {
	ExpectedRevision int64 `json:"expected_revision"`
	UpdateInput
}

type MigrateItemRequest struct {
	ExpectedRevision int64                      `json:"expected_revision"`
	KindVersion      int                        `json:"kind_version"`
	Fields           map[string]json.RawMessage `json:"fields"`
}

// AttentionRequest changes exactly one of Read and Deferred.
type AttentionRequest struct {
	ExpectedRevision int64  `json:"expected_revision"`
	Read             *bool  `json:"read,omitempty"`
	Deferred         *bool  `json:"deferred,omitempty"`
	AsHuman          string `json:"as_human,omitempty"`
}

type ResponsesRequest struct {
	Actions []Response `json:"actions"`
	AsHuman string     `json:"as_human,omitempty"`
}

type ResponsesResult struct {
	Results []ResponseResult `json:"results"`
}

type EventsQuery struct {
	BoardID int64
	Cursor  string
	Limit   int
	Wait    time.Duration
}

// EventsHeadQuery selects the same scope as EventsQuery. A zero BoardID
// selects the cross-board stream for administrators and integrations.
type EventsHeadQuery struct {
	BoardID int64
}

// EventsHeadResult holds the opaque cursor to pass to Events in the same scope.
type EventsHeadResult struct {
	Cursor string `json:"cursor"`
}

type InboxQuery struct {
	BoardID int64
	Limit   int
}

type InboxResult struct {
	Notices []Notice `json:"notices"`
}

type AckInboxRequest struct {
	BoardID   int64   `json:"board_id,omitempty"`
	NoticeIDs []int64 `json:"notice_ids"`
}

type AckInboxResult struct {
	Acknowledged int `json:"acknowledged"`
}

type WakeClaimRequest struct {
	BoardID   int64   `json:"board_id"`
	NoticeIDs []int64 `json:"notice_ids"`
	Claim     string  `json:"claim"`
	Release   bool    `json:"release"`
}

type WakeClaimResult struct {
	Changed int `json:"changed"`
}

type AgentSessionRequest struct {
	BoardID     int64  `json:"board_id"`
	PrincipalID string `json:"principal_id"`
	TTLSeconds  int    `json:"ttl_seconds"`
}

type AgentSession struct {
	Token     string    `json:"token"`
	TokenID   string    `json:"token_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

type HumanTicketRequest struct {
	PrincipalID string      `json:"principal_id"`
	BoardIDs    []int64     `json:"board_ids"`
	ReturnLink  *ReturnLink `json:"return_link,omitempty"`
}

type HumanTicket struct {
	Ticket string `json:"ticket"`
}

type DomainHandoff struct {
	URL string `json:"url"`
}

// SettingsChanges contains the setting keys and JSON values to update.
type SettingsChanges map[string]json.RawMessage
