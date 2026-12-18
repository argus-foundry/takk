## MODIFIED Requirements

### Requirement: Latest authored item comparison

The service SHALL retain the previous and resulting reviewable content and their revisions for each item's latest material authored update unless the comparison is explicitly redacted. Reviewable content includes kind, subject, body and authored typed fields, except action and todo trigger readiness alone. The service SHALL accept an optional plain-text `change_note` of up to 480 bytes after trimming and associate it with that edit. An omitted or blank note SHALL leave the new comparison without a note. The item update, comparison and invalidation SHALL commit atomically. The service SHALL flag an edit as pending only when the human had seen the item before it: the item was read, an earlier edit was still pending, or the edit reopens an answered decision. Item reads SHALL report whether the latest edit came after the human had seen the item. The service SHALL track whether the latest edit has been acknowledged through the existing revision-checked read operation. Marking an item read at its current revision SHALL acknowledge its latest authored edit even if the item is already read. Closing an item SHALL clear its pending edit indicator and retain the latest comparison or its redacted marker.

#### Scenario: Edit with a note

- **WHEN** an authorized caller updates authored content at the expected revision and supplies a change note
- **THEN** the comparison contains the prior and resulting authored content, both revisions, and the note
- **AND** the revised item follows the kind's existing unread-on-edit behavior

#### Scenario: An edit before the human has seen the item

- **WHEN** an author edits an item that the human has never read and that has no pending edit
- **THEN** the comparison is recorded but the edit is not pending and is not reported as made after the human saw the item

#### Scenario: A second edit before acknowledgment

- **WHEN** an author edits an item again while an earlier flagged edit is still pending
- **THEN** the new edit is pending and is reported as made after the human saw the item

#### Scenario: Another edit omits its note

- **WHEN** two material edits succeed in sequence and the latter omits the note
- **THEN** the latest comparison shows the version immediately before the second edit and the version produced by it, without the first note

#### Scenario: No reviewable content changes

- **WHEN** a request supplies only a valid change note, updates only integration fields or action or todo trigger readiness, or forces a refresh without changing reviewable content
- **THEN** it creates no comparison and leaves any existing comparison and its acknowledgment intact

#### Scenario: An edited item closes

- **WHEN** an item with an unacknowledged edit reaches a terminal state
- **THEN** its pending edit indicator is cleared
- **AND** the latest comparison remains available

#### Scenario: A rejected edit leaves the comparison intact

- **WHEN** a caller supplies a stale revision, invalid note or invalid content
- **THEN** the item, comparison and its acknowledgment stay as they were

### Requirement: Durable response history

The service SHALL preserve answer choices, notes and server-validated annotations in board history. Annotations SHALL preserve stable IDs, type, range context, quote and optional comment where allowed, subject to comparison redaction. For revisions covered by comparison redaction, the service SHALL clear stored authored snapshots and copied annotation text (quote, prefix and suffix) from native and imported receipts and identify the affected snapshots and excerpts as redacted. When an imported receipt's source revision is unknown, the copied authored content SHALL be cleared conservatively. Historical annotations embedded in imported items SHALL have their copied source text cleared in the live item and in any receipt that embeds it. Separately written notes and comments, receipt identities and revision metadata SHALL remain recoverable. A deletion suggestion SHALL remain feedback. A comment-only decision SHALL remain open without changing its revision or read state.

#### Scenario: Annotating a decision

- **WHEN** A human comments on a selected quote with a deletion suggestion
- **THEN** The original text and item revision remain intact and the annotation is recoverable from the receipt

#### Scenario: Feedback on a closed item

- **WHEN** A fresh answer or annotation targets an already resolved decision
- **THEN** The operation is rejected and creates no success receipt or notice

#### Scenario: Redact text retained by earlier feedback

- **WHEN** an item is redacted after a regular or imported receipt recorded a snapshot or annotation excerpt from a covered revision
- **THEN** receipt recovery omits the covered authored content and its copied excerpts
- **AND** receipt identity, outcome, revision metadata and separately written feedback remain accessible under the existing grants

### Requirement: Explicit revision of an answered decision

The service SHALL allow an authorized normal update with `reopen_answered: true` and materially changed reviewable content to reopen a built-in decision whose current terminal outcome is a submitted human answer. The item SHALL keep its ID and pinned kind version, return to its initial state unread, and retain the answer as historical context associated with the version the human answered. Only eligible decisions SHALL reopen. First-run setup items and terminal items with other outcomes SHALL remain closed. Reopening SHALL preserve existing receipt and delivery identities. Redaction SHALL clear prior answer labels sourced from covered revisions and redact any covered copies kept in receipts and delivery records. Reopening a decision on an archived board SHALL unarchive the board, as posting a new item does.

#### Scenario: Reopen after the selected option is removed

- **WHEN** an authorized author removes the selected option from a human-answered decision and explicitly requests reopening at the current revision
- **THEN** the same item is open and unread with its edited options
- **AND** the prior answer retains the original option label and is flagged as historical

#### Scenario: Editing a closed decision requires an explicit reopen

- **WHEN** a caller edits a terminal decision without requesting reopening, or requests reopening with no material edit or on an ineligible item
- **THEN** the service rejects the request without changing its state or historical response

#### Scenario: An old answer retry arrives after reopening

- **WHEN** a previously accepted answer is retried with the same action ID and payload
- **THEN** the service replays the original receipt and leaves the revised item open
- **AND** a new answer to the current revision can resolve the revised decision and generate its own receipt and notice

#### Scenario: Reopening cannot be combined with integration updates

- **WHEN** a caller sets `reopen_answered` together with a kind change, a forced refresh or an integration-only update
- **THEN** the service rejects the request without changing the item

#### Scenario: A reopened decision closes again

- **WHEN** a reopened decision is answered again or otherwise closed
- **THEN** its stale prior answer and pending edit indicator are cleared
- **AND** the latest comparison or its redacted marker remains available

#### Scenario: A deferred decision is reopened

- **WHEN** a decision that was deferred when the human answered it is reopened
- **THEN** it returns to the open queue unread rather than staying deferred

#### Scenario: A reopened decision on an archived board

- **WHEN** an author reopens an answered decision on an archived board
- **THEN** the board is unarchived so the human can see the decision

## ADDED Requirements

### Requirement: Redact the latest authored comparison

The service SHALL let the authenticated item author with update access, or a human with response access to the item, redact the latest authored comparison. The service SHALL verify item and board visibility and the expected current item revision. An author MAY combine redaction with an update to reviewable content, including an otherwise permitted reopen, to redact the comparison created by that update. A human SHALL be limited to redaction alone. Redaction alone SHALL work for open and terminal items without changing authored revision, current content, read and acknowledgment state, response state, or board archive state. The service SHALL reject requests that combine redaction with an integration-only update or forced refresh.

A successful redaction SHALL remove the stored before and after snapshots and change note and retain a content-free redacted marker for the comparison. It SHALL record a cutoff through the authored revision immediately before the redacted edit. Redaction and any accompanying item edit, cleanup and event SHALL commit atomically. Repeating redaction alone at the current item revision when there is no comparison or it is already redacted SHALL succeed without creating a comparison or emitting another invalidation. Subsequent ordinary material edits SHALL create normal comparisons without restoring earlier content or moving the recorded cutoff backward.

#### Scenario: Remove sensitive text in one author update

- **WHEN** the author replaces sensitive authored text at the current revision and requests redaction in the same update
- **THEN** the revised item and redacted comparison state commit together
- **AND** the old comparison content and change note are absent from the stored comparison and all service reads

#### Scenario: Redact an existing closed comparison

- **WHEN** a permitted human or item author redacts a closed item at its current revision
- **THEN** its prior comparison is replaced by redacted metadata and the item remains closed at the same revision
- **AND** a repeat request succeeds without emitting another invalidation

#### Scenario: Reject a stale or unauthorized request

- **WHEN** a caller lacks the required access, or the item revision is stale
- **THEN** the service refuses the request and leaves current content, history and invalidation state intact

#### Scenario: Continue reviewing later edits

- **WHEN** an author later edits an open item without asking for redaction
- **THEN** normal comparison resumes with the version immediately before that later edit
- **AND** previously redacted revisions remain covered by the redaction cutoff
