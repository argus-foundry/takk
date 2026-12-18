## MODIFIED Requirements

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

## ADDED Requirements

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
