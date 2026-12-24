package board

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrInvalid         = errors.New("invalid board operation")
	ErrForbidden       = errors.New("board operation forbidden")
	ErrUnauthenticated = errors.New("invalid or expired credential")
	ErrNotFound        = errors.New("board resource not found")
	ErrConflict        = errors.New("board revision or identity conflict")
	ErrClosed          = errors.New("item is closed")
)

type OwnershipMode string

const (
	ProjectMode OwnershipMode = "project"
	SessionMode OwnershipMode = "session"
	NamedMode   OwnershipMode = "named"
)

type Settings struct {
	Mode                   OwnershipMode
	Namespace              string
	Name                   string
	AllowOverride          bool
	EnabledKinds           []string
	EventRetention         int
	HumanSessionBoardLimit int
	TrustedOrigins         []string
	TrustForwardedHeaders  bool
}

type Role string

const (
	Administrator Role = "administrator"
	Integration   Role = "integration"
	Agent         Role = "agent"
	Human         Role = "human"
)

type Grant uint32

const (
	GrantRead Grant = 1 << iota
	GrantPost
	GrantUpdate
	GrantRespond
	GrantCreateBoard
	GrantAuthorKind
	GrantManageBoard
	GrantInbox
	GrantDelegate
)

const allGrants = GrantRead | GrantPost | GrantUpdate | GrantRespond | GrantCreateBoard | GrantAuthorKind | GrantManageBoard | GrantInbox | GrantDelegate

type Principal struct {
	ID      string
	Role    Role
	Project string
	Session string
	Grants  Grant
}

type Credential struct {
	secret  string
	browser bool
}

func Bearer(secret string) Credential { return Credential{secret: secret} }
func (Credential) String() string     { return "[redacted credential]" }
func (Credential) GoString() string   { return "[redacted credential]" }

type Token struct {
	ID          string
	PrincipalID string
	BoardID     int64
	ExpiresAt   time.Time
	Revoked     bool
}

type IssuedToken struct {
	Token
	Secret string `json:"-"`
}

func (IssuedToken) String() string   { return "[issued token]" }
func (IssuedToken) GoString() string { return "[issued token]" }

type Board struct {
	ID            int64         `json:"id"`
	Name          string        `json:"name"`
	Mode          OwnershipMode `json:"mode"`
	Owner         string        `json:"owner"`
	ExternalKey   string        `json:"external_key,omitempty"`
	ParentBoardID int64         `json:"parent_board_id,omitempty"`
	SortOrder     int           `json:"sort_order"`
	Title         string        `json:"title"`
	Hidden        bool          `json:"hidden"`
	// Archived boards leave Decide's rail but stay readable and answerable.
	// Posting a new item or unarchiving brings them back.
	Archived   bool       `json:"archived"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

// BoardPatch changes only supplied properties. Zero clears the parent and an
// empty external key removes it.
type BoardPatch struct {
	ExternalKey   *string `json:"external_key,omitempty"`
	ParentBoardID *int64  `json:"parent_board_id,omitempty"`
	SortOrder     *int    `json:"sort_order,omitempty"`
	Title         *string `json:"title,omitempty"`
	Hidden        *bool   `json:"hidden,omitempty"`
}

type Item struct {
	ID                 int64                      `json:"id"`
	BoardID            int64                      `json:"board_id"`
	Kind               string                     `json:"kind"`
	KindVersion        int                        `json:"kind_version"`
	Subject            string                     `json:"subject"`
	Body               string                     `json:"body"`
	Fields             map[string]json.RawMessage `json:"fields,omitempty"`
	State              string                     `json:"state"`
	Terminal           bool                       `json:"terminal"`
	Revision           int64                      `json:"revision"`
	StorageGeneration  int64                      `json:"storage_generation,omitempty"`
	Read               bool                       `json:"read"`
	AttentionUnread    bool                       `json:"attention_unread"`
	CreatedAt          time.Time                  `json:"created_at"`
	UpdatedAt          time.Time                  `json:"updated_at"`
	DeferredAt         *time.Time                 `json:"deferred_at,omitempty"`
	StartedAt          *time.Time                 `json:"started_at,omitempty"`
	Author             string                     `json:"author"`
	UpdatedBy          string                     `json:"updated_by"`
	AuthorPrincipal    string                     `json:"author_principal"`
	UpdatedByPrincipal string                     `json:"updated_by_principal"`
	Assignee           string                     `json:"assignee"`
	Outcome            string                     `json:"outcome,omitempty"`
	Choice             string                     `json:"choice,omitempty"`
	Note               string                     `json:"note,omitempty"`
	ResolvedBy         string                     `json:"resolved_by,omitempty"`
	ResolvedByRole     Role                       `json:"resolved_by_role,omitempty"`
	Annotations        []Annotation               `json:"annotations,omitempty"`

	AnnotationSourcesRedacted bool `json:"annotation_sources_redacted,omitempty"`

	// ChangeRevision is the revision produced by the latest authored edit that
	// has a comparison. Zero means the item has none.
	ChangeRevision int64 `json:"change_revision,omitempty"`
	// ChangeUnread reports that the latest authored edit made the item unread
	// and no one has marked it read since.
	ChangeUnread bool `json:"change_unread,omitempty"`
	// ChangeAfterRead reports that the latest authored edit came after the
	// reviewer had seen the item, so the comparison is shown to them.
	ChangeAfterRead         bool  `json:"change_after_read,omitempty"`
	ChangeRedacted          bool  `json:"change_redacted,omitempty"`
	RedactedThroughRevision int64 `json:"redacted_through_revision,omitempty"`
	// PriorAnswer is the answer a reopened decision had before its author revised it.
	PriorAnswer *PriorAnswer `json:"prior_answer,omitempty"`
	// SentBack is set while a person has handed the item back to its agent. The
	// work was not done, and the item does not wait on a person.
	SentBack *SentBack `json:"sent_back,omitempty"`
}

// SentBack records why a person handed an item back. An authored edit or a
// resolution removes it; the receipt keeps the history.
type SentBack struct {
	ActionID    string `json:"action_id"`
	PrincipalID string `json:"principal_id"`
	// Revision is the item revision the person sent back.
	Revision    int64        `json:"revision"`
	By          string       `json:"by"`
	Note        string       `json:"note,omitempty"`
	Annotations []Annotation `json:"annotations,omitempty"`
	// AttachmentIDs name the reply images kept with the receipt.
	AttachmentIDs             []string  `json:"attachment_ids,omitempty"`
	At                        time.Time `json:"at"`
	AnnotationSourcesRedacted bool      `json:"annotation_sources_redacted,omitempty"`
}

// PriorAnswer summarizes a human answer to an earlier version of a decision.
// It stays on the open item until the decision closes again.
type PriorAnswer struct {
	ActionID    string    `json:"action_id,omitempty"`
	Revision    int64     `json:"revision,omitempty"`
	Choice      string    `json:"choice,omitempty"`
	ChoiceLabel string    `json:"choice_label,omitempty"`
	Note        string    `json:"note,omitempty"`
	ResolvedBy  string    `json:"resolved_by,omitempty"`
	At          time.Time `json:"at"`
	Stale       bool      `json:"stale"`
}

// ItemVersion is the reviewable content of one item revision: the kind,
// subject, body and authored fields. Integration-only fields and action or
// todo trigger readiness are left out.
type ItemVersion struct {
	Revision    int64                      `json:"revision"`
	Kind        string                     `json:"kind"`
	KindVersion int                        `json:"kind_version"`
	Subject     string                     `json:"subject"`
	Body        string                     `json:"body"`
	Fields      map[string]json.RawMessage `json:"fields,omitempty"`
	UpdatedAt   time.Time                  `json:"updated_at"`
	UpdatedBy   string                     `json:"updated_by"`
}

// ItemChange compares the version before an item's latest authored edit with
// the version that edit produced.
type ItemChange struct {
	ItemID   int64       `json:"item_id"`
	Before   ItemVersion `json:"before,omitzero"`
	After    ItemVersion `json:"after,omitzero"`
	Redacted bool        `json:"redacted,omitempty"`
	Revision int64       `json:"revision,omitempty"`
	Note     string      `json:"note,omitempty"`
	// Reopened reports that the edit reopened an answered decision.
	Reopened bool      `json:"reopened,omitempty"`
	At       time.Time `json:"at"`
	// Pending reports that the edit is unread on an open item.
	Pending bool `json:"pending"`
}

type PostInput struct {
	Kind     string                     `json:"kind"`
	Subject  string                     `json:"subject"`
	Body     string                     `json:"body"`
	Fields   map[string]json.RawMessage `json:"fields,omitempty"`
	Assignee string                     `json:"assignee,omitempty"`
	// Actor is an optional registered identity for audited integration writes.
	Actor string `json:"actor,omitempty"`
}

type UpdateInput struct {
	Subject *string `json:"subject,omitempty"`
	Body    *string `json:"body,omitempty"`
	// Kind changes the pinned definition and replaces Fields.
	Kind string `json:"kind,omitempty"`
	// Fields merges by key when the kind stays the same. A JSON null removes that key.
	Fields                map[string]json.RawMessage `json:"fields,omitempty"`
	Actor                 string                     `json:"actor,omitempty"`
	ForceRefresh          bool                       `json:"force_refresh,omitempty"`
	IntegrationOnlyUpdate bool                       `json:"integration_only_update,omitempty"`
	ExpectedGeneration    *int64                     `json:"expected_generation,omitempty"`
	// ChangeNote says what changed and why. It is plain text of at most 480
	// bytes after trimming and is kept with the latest authored comparison.
	ChangeNote string `json:"change_note,omitempty" jsonschema:"Optional plain text of at most 480 bytes saying what changed and why. The human sees it beside the comparison."`
	// ReopenAnswered reopens a decision a human has answered. It needs a
	// material edit and keeps the earlier answer as stale history.
	ReopenAnswered bool `json:"reopen_answered,omitempty" jsonschema:"Set true with a material edit to reopen a decision the human already answered. The earlier answer is kept and shown as stale."`
	RedactPrevious bool `json:"redact_previous,omitempty" jsonschema:"Remove the previous version and covered historical copies. Use with the edit that removes sensitive text or by itself to redact an existing comparison."`
}

// OrderRecentTerminal selects terminal items by finish time and then ID, descending.
const OrderRecentTerminal = "recent_terminal"

// ListFilter selects items on a board. The default order is ascending by ID.
type ListFilter struct {
	Kind               string
	State              string
	IncludeClosed      bool
	IncludeDeferred    bool
	AfterID            int64
	Limit              int
	IncludeDefinitions bool
	// IncludeComments returns the caller's sent comments with the default order.
	IncludeComments bool
	// OrderRecentTerminal selects only terminal items. It ignores IncludeClosed
	// and IncludeDeferred and uses PageCursor for paging.
	Order string
	// ExcludeKind and PageCursor apply to OrderRecentTerminal only.
	ExcludeKind string
	PageCursor  string
}

type ItemCounts struct {
	Open     int `json:"open"`
	Deferred int `json:"deferred"`
	Closed   int `json:"closed"`
	Unread   int `json:"unread"`
	Ready    int `json:"ready"`
	// Returned counts sent-back items. They are unresolved but in no other count.
	Returned int `json:"returned"`
}

type Counts struct {
	ItemCounts
	ByKind map[string]ItemCounts `json:"by_kind"`
}

type BoardCount struct {
	BoardID int64 `json:"board_id"`
	Counts
}

type Snapshot struct {
	Items       []Item `json:"items"`
	Counts      Counts `json:"counts"`
	Cursor      string `json:"cursor"`
	NextID      int64  `json:"next_id,omitempty"`
	Definitions []Kind `json:"definitions,omitempty"`
	// NextPageCursor continues a recent terminal page. Use Cursor for Events.
	NextPageCursor string `json:"next_page_cursor,omitempty"`
	// Comments are the caller's own comments on the listed items still open.
	Comments []SentComment `json:"comments,omitempty"`
}

// SentComment is a comment response its sender can read back while the item is
// open. The receipt is its only copy, so redaction applies to it.
type SentComment struct {
	ItemID        int64        `json:"item_id"`
	ActionID      string       `json:"action_id"`
	PrincipalID   string       `json:"principal_id"`
	Note          string       `json:"note,omitempty"`
	Annotations   []Annotation `json:"annotations,omitempty"`
	AttachmentIDs []string     `json:"attachment_ids,omitempty"`
	At            time.Time    `json:"at"`
}

type Response struct {
	AttachmentIDs    []string     `json:"attachment_ids,omitempty"`
	ActionID         string       `json:"action_id"`
	ItemID           int64        `json:"item_id"`
	ExpectedRevision int64        `json:"expected_revision"`
	Action           string       `json:"action"`
	Choice           string       `json:"choice,omitempty"`
	Note             string       `json:"note,omitempty"`
	Annotations      []Annotation `json:"annotations,omitempty"`
	Actor            string       `json:"actor,omitempty"`
	// Fields patches protected fields atomically with a terminal transition.
	Fields             map[string]json.RawMessage `json:"fields,omitempty"`
	ExpectedGeneration *int64                     `json:"expected_generation,omitempty"`
}

type ResponseResult struct {
	ActionID           string              `json:"action_id"`
	ItemID             int64               `json:"item_id"`
	Outcome            string              `json:"outcome"`
	Receipt            *Receipt            `json:"receipt,omitempty"`
	Item               *Item               `json:"item,omitempty"`
	AnnotationOutcomes []AnnotationOutcome `json:"annotation_outcomes,omitempty"`
	Error              string              `json:"error,omitempty"`
}

type Receipt struct {
	Attachments        []ReplyAttachment   `json:"attachments,omitempty"`
	ActionID           string              `json:"action_id"`
	OriginalRevision   int64               `json:"original_revision"`
	OriginalUpdatedAt  time.Time           `json:"original_updated_at,omitzero"`
	Action             string              `json:"action"`
	Result             string              `json:"result"`
	Item               Item                `json:"item"`
	Choice             string              `json:"choice,omitempty"`
	Note               string              `json:"note,omitempty"`
	Annotations        []Annotation        `json:"annotations,omitempty"`
	AnnotationOutcomes []AnnotationOutcome `json:"annotation_outcomes,omitempty"`
	PrincipalID        string              `json:"principal_id"`
	Actor              string              `json:"actor"`
	RelayedBy          string              `json:"relayed_by,omitempty"`
	At                 time.Time           `json:"at"`

	ItemRedacted              bool `json:"item_redacted,omitempty"`
	AnnotationSourcesRedacted bool `json:"annotation_sources_redacted,omitempty"`
}

type Event struct {
	ID          int64     `json:"id"`
	BoardID     int64     `json:"board_id"`
	ItemID      int64     `json:"item_id"`
	Revision    int64     `json:"revision"`
	Operation   string    `json:"operation"`
	At          time.Time `json:"at"`
	PrincipalID string    `json:"principal_id,omitempty"`
	RelayedBy   string    `json:"relayed_by,omitempty"`
}

type EventPage struct {
	Events     []Event `json:"events"`
	Cursor     string  `json:"cursor"`
	More       bool    `json:"more"`
	Resnapshot bool    `json:"resnapshot"`
}

type ReceiptRef struct {
	AttachmentCount int    `json:"attachment_count,omitempty"`
	ActionID        string `json:"action_id"`
	Action          string `json:"action"`
	PrincipalID     string `json:"principal_id"`
	Actor           string `json:"actor,omitempty"`
	ItemID          int64  `json:"item_id"`
	Result          string `json:"result"`
}

type Notice struct {
	ID          int64        `json:"id"`
	BoardID     int64        `json:"board_id"`
	Summary     string       `json:"summary"`
	Feedback    []ReceiptRef `json:"feedback"`
	At          time.Time    `json:"at"`
	WakeClaimed bool         `json:"wake_claimed,omitempty"`
}
