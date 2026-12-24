# board-api Specification

## Purpose

Define the standalone service, its versioned REST contract and the scope of human and agent credentials.
## Requirements
### Requirement: Standalone service

A single long-running Go binary SHALL serve versioned JSON REST, MCP and `/decide` with persistent SQLite in local single-user and independently hosted single-user deployments. Local mode SHALL bind on loopback by default and protected connections off loopback SHALL use TLS.

#### Scenario: Hosted use survives restart

- **WHEN** A standalone installation receives an item over REST and restarts against its existing database
- **THEN** The authorized human can still see the item in Decide

#### Scenario: An operator exposes the service off loopback

- **WHEN** The operator configures a non-loopback listener
- **THEN** Startup requires a TLS certificate and private key, and Decide exchanges tickets only on the same HTTPS origin

### Requirement: Scoped principals

The REST API SHALL authorize administrator, integration, agent and human principals with principal-specific grants. Agent credentials SHALL bind to registered identity and session. The service SHALL check expiry, revocation, board membership and operation grants on every operation, including polls. Delegated integration writes SHALL preserve the audited actor. Board creation and kind authorship SHALL be distinct grants.

#### Scenario: A caller supplies another board ID

- **WHEN** An agent with access to one board supplies another board ID and a plausible project label
- **THEN** The request is denied and discloses no board contents

#### Scenario: A creator tries to publish a kind

- **WHEN** An agent with board creation permission lacks the kind-author grant
- **THEN** The kind definition is rejected

### Requirement: Board and item resources

Versioned REST SHALL expose board resolve, list, create and settings under `/api/boards/…`, including kind discovery, item listing and posting, and response batches. It SHALL expose direct item reads and mutation under `/api/items/…`. Item lists SHALL support filters and pagination and include counts and a replay cursor. Mutations SHALL check expected revisions where applicable.

#### Scenario: An agent posts then edits through REST

- **WHEN** It targets an accessible board and supplies the current expected revision on edit
- **THEN** Reads return the same item ID with a new revision

#### Scenario: A stale edit is submitted

- **WHEN** Another request already changed the revision
- **THEN** The API returns a conflict and leaves the current item intact

### Requirement: Idempotent action receipts

Response batches SHALL return per-action outcomes and persist accepted action receipts with action ID, payload fingerprint, original revision and full feedback. An exact retry SHALL replay the original receipt before checking the current item revision, using its sanitized form if comparison redaction has cleared any stored content. Reuse of an action ID with different content SHALL conflict. Receipt recovery SHALL require the corresponding board and operation grants.

#### Scenario: Retry after later resolution

- **WHEN** A client retries an accepted comment after restart and a later answer changes the item state
- **THEN** It receives the original receipt without a duplicate change or notice

#### Scenario: A batch contains a stale action

- **WHEN** A second action in the same board batch is valid
- **THEN** The valid action commits, the stale action reports a conflict and only the accepted action produces a success receipt

#### Scenario: Retry an action after redaction

- **WHEN** a client retries an accepted action after its receipt was sanitized by comparison redaction
- **THEN** the replay returns the same receipt identity and outcome with the redacted content absent
- **AND** it produces no duplicate change or notice

### Requirement: Board kinds follow-default setting

`GET /api/boards/{board}/settings` SHALL return `kinds`, the board's configured list including turned-off kinds, and `follows_default`, true when the board has no list of its own. `PATCH /api/boards/{board}/settings` SHALL accept exactly one of `{"kinds": [...]}`, which gives the board its own list, or `{"follows_default": true}`, which removes it. The response SHALL return the kinds the board now offers and `follows_default`. A body that sends neither, sends `kinds` as null, sends both, or sends `follows_default` false without a list SHALL be rejected as invalid input and leave the board unchanged.

#### Scenario: A board is reset

- **WHEN** an administrator patches a board with its own list using `{"follows_default": true}`
- **THEN** the response has `follows_default` true and lists the default kinds that are on
- **AND** a following GET returns `follows_default` true

#### Scenario: An ambiguous write is refused

- **WHEN** a client patches with `{}`, `{"kinds": null}` or both fields
- **THEN** the response is 400 and the board keeps its list

### Requirement: Board archive routes

REST SHALL expose `POST /api/v1/boards/{board}/archive` and `POST /api/v1/boards/{board}/unarchive`, which return the board. The archive route SHALL accept a Decide browser session with its CSRF token. Board resources SHALL include `archived` and, when archived, `archived_at`. Board lists SHALL include archived boards.

#### Scenario: Archive and unarchive through REST

- **WHEN** a human archives a board and an agent then unarchives it through REST
- **THEN** the responses show `archived: true` and then `archived: false`
- **AND** the agent's board list includes the board throughout

### Requirement: Item edit comparison resources

Item PATCH SHALL accept optional `change_note` and the explicit `reopen_answered` flag from the shared update contract. Scoped item reads and board snapshots SHALL indicate whether a latest authored comparison exists whether it is pending for an unread item, and whether the latest edit came after the human had seen the item (`change_after_read`). A dedicated item comparison resource SHALL return the latest change record when present under the same visibility rules as the item itself. The comparison SHALL report whether it is pending and whether the edit reopened an answered decision. Item reads and board snapshots SHALL include `prior_answer` on a reopened decision until it closes again, carrying the earlier answer's action ID, the revision it answered when known, its choice, its choice label unless cleared by redaction, its note, who answered, when, and a stale flag. If a note is invalid, the update error SHALL identify `change_note` and the accepted shape.

#### Scenario: Inspect a previous version

- **WHEN** an authorized caller retrieves the comparison for an item that has been materially edited
- **THEN** it receives the previous and resulting authored content, their revisions, and the change note when supplied

#### Scenario: Historical content follows item access

- **WHEN** a caller without access to an item requests its comparison
- **THEN** the request is refused using the same visibility behavior as an item read

#### Scenario: An item has no recorded edit

- **WHEN** a caller reads an item whose latest authored comparison has never been recorded, including a legacy item
- **THEN** the item is returned without a change indicator or fabricated comparison
- **AND** a request for its comparison reports that none exists

### Requirement: Item comparison redaction over REST

`PATCH /api/items/{item}` SHALL accept optional boolean `redact_previous` with the shared redaction behavior and an explicit expected current item revision. An eligible human request SHALL contain redaction alone and use the existing authenticated browser protections and scoped review access. Omitting the flag or setting it false SHALL preserve ordinary PATCH behavior. Scoped item reads and board snapshots SHALL report when the latest comparison was redacted and the revision through which authored text was redacted. `GET /api/items/{item}/change` SHALL return a redacted marker and comparison metadata for a redacted comparison, omitting the before and after snapshots and note. It SHALL continue to distinguish an absent comparison from an explicitly redacted one.

#### Scenario: A REST caller reads a redacted comparison

- **WHEN** an authorized caller reads a redacted comparison
- **THEN** the response marks it redacted and contains no stored before or after content or change note

#### Scenario: A human tries to edit current content

- **WHEN** a human sends redaction together with a change to current item content
- **THEN** the service rejects the request before applying either change

#### Scenario: A redaction request omits its expected revision

- **WHEN** a caller requests redaction without an expected current item revision
- **THEN** the request is rejected without changing the comparison or history

### Requirement: Stage and read scoped reply images

The service SHALL accept one image per review-session PUT to `/api/v1/boards/{board}/items/{item}/reply-attachments/{attachment}` with a caller-generated opaque ID and expected revision. It SHALL enforce the 25 MiB binary cap, verify the actual image format against PNG, JPEG, WebP and GIF, and reject invalid or oversized image data. An identical PUT SHALL be idempotent and changed content under the same ID SHALL be rejected. The existing JSON response endpoint SHALL accept distinct `attachment_ids` staged in the same review session without imposing an image count cap. Authorized reads at `/api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}` SHALL require the same scope and grants as receipt reads and return the original bytes of a live attachment belonging to that receipt. Browser writes SHALL retain Origin and CSRF validation. Image responses SHALL use the validated MIME type and carry no-store and nosniff headers.

#### Scenario: An image claims a false media type

- **WHEN** a reviewer submits HTML labeled as PNG or sends a body larger than 25 MiB
- **THEN** the request fails and the service stages no image

#### Scenario: A reviewer opens a full-size receipt image

- **WHEN** an authorized caller fetches a staged and accepted 12 MiB PNG
- **THEN** the response matches the original bytes

#### Scenario: A page session tries to fetch an image from another board

- **WHEN** a browser has a valid review session for a different board and requests a known attachment URL
- **THEN** the service refuses to return the image

#### Scenario: Retry the accepted JSON response

- **WHEN** a caller repeats an accepted action with the same payload and attachment IDs
- **THEN** it receives the original receipt subject to current redaction, without an additional image binding or notice

### Requirement: Search items across boards

The service SHALL provide `GET /api/v1/search?q=` for agent bearer and browser review credentials. It SHALL search only boards the caller can read, including archived boards, and include open, deferred and resolved items. A `q` that is digits with an optional leading `#` SHALL return the item with that number first when readable. Every query SHALL also match items whose subject, body or reviewer note contains the text, case-insensitively for ASCII letters. Results SHALL list open items before resolved ones and carry the item number, subject, kind, state, whether it is resolved, its board ID, the board's title and whether that board is archived. The optional `limit` SHALL default to 20 and be at most 50. A blank, over-long or repeated `q`, or an invalid `limit`, SHALL be rejected as invalid.

#### Scenario: Find an item by number

- **WHEN** a reviewer searches `#3` and item 3 is on a board they can read
- **THEN** item 3 is the first result with its board's title

#### Scenario: Find text across boards

- **WHEN** two boards each have an item whose body contains "Deploy" and a caller searches `deploy`
- **THEN** both items are returned, open items before resolved ones

#### Scenario: Items on unreadable boards stay hidden

- **WHEN** a caller searches for the number or text of an item on a board outside their scope or on a hidden board
- **THEN** the results omit it

### Requirement: Read the agent variant of a receipt attachment

`GET /api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}` SHALL accept an optional `variant` query parameter. Omitting it or specifying `original` SHALL return the original. Specifying `agent` SHALL return the stored agent copy, reuse the original if it fits the agent limits, or derive the copy through the shared agent image read when needed. Agent bytes SHALL fit within 2048 pixels on the longest edge and 3.5 MiB. Any other variant, including an empty or repeated value, SHALL be rejected with HTTP 400. Both variants SHALL enforce receipt authorization, board visibility and attachment redaction, use the media type of the returned bytes, and carry no-store and nosniff headers.

The Go client SHALL expose `GetAgentReplyImage` to request the agent variant with its configured authentication and return the binary bytes and response media type. HTTP failures SHALL use the client's standard API error type.

#### Scenario: Fetch the stored agent copy

- **WHEN** an authorized caller requests the agent variant of a live attachment with a stored copy
- **THEN** the response contains that copy's bytes and media type

#### Scenario: Fetch an attachment that already fits the agent limits

- **WHEN** an authorized caller requests the agent variant of an attachment whose original fits the agent limits
- **THEN** the response contains the original bytes and media type

#### Scenario: Select the original

- **WHEN** an authorized caller omits the variant or selects `original`
- **THEN** the response contains the original bytes and media type

#### Scenario: Request an invalid variant

- **WHEN** an authorized caller specifies an unsupported, empty or repeated variant
- **THEN** the service returns HTTP 400

#### Scenario: Read a protected attachment

- **WHEN** an unauthenticated caller requests the agent variant, a caller cannot view its receipt, or the attachment has been redacted
- **THEN** the service returns the corresponding error without image bytes

#### Scenario: Fetch through the Go client

- **WHEN** a caller requests the agent image using an authenticated Go client
- **THEN** the client sends the request to the agent variant route and returns the binary response and media type

### Requirement: Sent comments on the item list
The item list SHALL accept `include_comments=true` and then return `comments`: the caller's own comment responses on the listed items that are still open, oldest first and at most the latest 10 per item, each with its item, action ID, principal, note, annotations, image attachment IDs and time. It SHALL read the stored receipts and SHALL reflect redaction. It SHALL NOT return another principal's comments.

#### Scenario: Two principals comment
- **WHEN** two principals comment on one open item and one of them lists with `include_comments=true`
- **THEN** only that principal's comment is returned

#### Scenario: The item closes
- **WHEN** a commented item is resolved
- **THEN** its comments are not returned

