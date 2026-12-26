# board-items Specification

## Purpose

Define board ownership, kind configuration, item revisions and the rules for applying human responses.
## Requirements
### Requirement: Configurable board ownership

The service SHALL resolve an authorized default board idempotently by installation namespace and configured project, session or named ownership key. It SHALL report missing required context. With manual override enabled, an agent with board-create permission SHALL be able to create a named board and select an accessible explicit board per request or for its session.

#### Scenario: Linked worktrees share the project board

- **WHEN** Two registered worktrees of the same repository resolve their defaults in project mode
- **THEN** Both receive the same board ID

#### Scenario: Manual selection is session-scoped

- **WHEN** An authorized agent creates and selects a named override
- **THEN** Future posts from that session use the selected board, while existing items and other sessions retain their board

### Requirement: Declarative, versioned kinds

The service SHALL ship decision, FYI, action and todo definitions and allow authorized API callers to publish arbitrary namespaced kinds within configured resource limits. Each immutable version SHALL define usage guidance, fields, states, transitions, presentation and delivery. Existing items SHALL retain their stored version until an explicit validated migration or a validated integration re-kind. Kind definitions SHALL use supported declarative primitives and MUST NOT execute code or grant access. Enabling a published kind on one board SHALL leave the enabled kinds on other boards intact.

#### Scenario: An installation enables seven kinds

- **WHEN** An authorized caller publishes three custom kinds and enables them alongside the four presets
- **THEN** Agents can discover all seven with their purposes and post items that validate against the selected definitions

#### Scenario: A kind definition changes

- **WHEN** An item pinned to version one is read after version two is published
- **THEN** Its validation, history and controls still use version one

### Requirement: Item state and revisions

The service SHALL persist stable item and board IDs, kind version, subject and body, typed fields, revision, state, timestamps and actor attribution. It SHALL validate field values and transitions against the pinned definition and actor grants. A material edit SHALL mark the item unread for a kind configured for that behavior. A read acknowledgment MUST NOT clear attention on a newer revision.

#### Scenario: An edit races a read acknowledgment

- **WHEN** An agent materially edits the item after a human opens the previous revision
- **THEN** The older read acknowledgment cannot mark the edited revision read

### Requirement: Preset transitions

Decision SHALL support free-text or structured answers, including a required note for an alternate choice when configured, and non-resolving comments. Its latest version SHALL also support dismissal, with a notice for human dismissal. An agent SHALL be able to dismiss only decisions they authored or are assigned. FYI SHALL support read, comment and silent dismiss. Action SHALL support defer, done and, in its latest version, send back. Todo SHALL support readiness or trigger metadata, human start, done or dropped and, in its latest version, send back. Started todos SHALL remain open. In the latest preset, administrators, integrations and agents who authored the item or are assigned to it SHALL be able to resolve a started todo. Command and trigger fields SHALL be descriptive.

#### Scenario: Starting a todo preserves its work

- **WHEN** A human starts a current, open todo with trigger metadata
- **THEN** It stays open with a start timestamp and the original trigger
- **AND** an authoring or assigned agent, integration or administrator can resolve it while a human cannot mark it done or dropped

#### Scenario: New preset versions are released

- **WHEN** a new decision, FYI or todo is posted after an updated preset is published
- **THEN** the new item uses the latest definition and existing items retain the transitions of their pinned version

#### Scenario: Invalid action outcome

- **WHEN** A human attempts to drop an action item
- **THEN** The transition is rejected and creates no completion notice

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

### Requirement: Installation kind catalog

The service SHALL keep an installation-wide catalog of kinds. Each kind SHALL have one origin: built-in (decision, fyi, action and todo), created by the owner in Settings, or published by an authorized API caller (host). The catalog SHALL record whether a kind is turned off and whether a Settings kind is deleted.

A board's configured kinds SHALL be its own list or, when it has none, the default list: the configured `kinds` setting followed by every kind the owner added in Settings. Custom kinds that first-run setup created from the `kinds` setting SHALL stay in the default list only while that setting names them. A board's effective kinds SHALL be its configured kinds without turned-off or deleted kinds. Kind discovery and posting SHALL use effective kinds. Board settings reads SHALL return configured kinds. Turning a kind off SHALL apply on every board, and turning it on again SHALL restore it on every board whose configured kinds include it.

A post or re-kind to a turned-off kind SHALL be rejected as invalid input with a message that names the Settings Kinds control. A post or re-kind to a deleted kind, or a board list that names one, SHALL be rejected as invalid input.

The owner's usage guidance for a kind SHALL be its purpose. Changing the guidance of a Settings kind SHALL publish its next immutable version, and existing items SHALL keep their stored version. Built-in guidance SHALL be stored for the installation and applied to the latest built-in version; resetting it SHALL restore the default guidance. Built-in kinds SHALL NOT be deletable. Host kinds SHALL NOT be turned off, deleted or edited through Settings. Publishing a kind through the API SHALL be rejected as a conflict when the owner created that key in Settings and has not deleted it.

Settings kinds SHALL use a namespaced key and the shape of the latest FYI preset. Deleting a Settings kind SHALL remove it from every board's own list and from the `kinds` setting, and a board left without kinds SHALL use the default list. Its versions SHALL be retained so existing items still render and can be answered and closed. Turning off or deleting a kind SHALL be rejected when no published kind would remain in the effective default list. When an API caller publishes a key the owner deleted, it SHALL become a host kind that is on.

#### Scenario: A kind is turned off

- **WHEN** the owner turns off todo and an agent lists kinds and then posts a todo
- **THEN** todo is missing from the listed kinds on every board
- **AND** the post is rejected with a message that names the Settings Kinds control

#### Scenario: A kind is turned on again

- **WHEN** the owner turns todo on again
- **THEN** boards whose configured kinds include todo offer it again

#### Scenario: A Settings kind is deleted

- **WHEN** the owner deletes a Settings kind that has an open item
- **THEN** no board offers the kind and posts of it are rejected
- **AND** the open item still renders and the owner can close it

#### Scenario: Built-in and host kinds are protected

- **WHEN** the owner tries to delete a built-in kind or change a host kind
- **THEN** the service refuses and the kind is unchanged

#### Scenario: An API caller publishes over an owner's kind

- **WHEN** an API caller publishes a kind whose key the owner created in Settings
- **THEN** the service rejects it as a conflict and the owner's kind is unchanged

#### Scenario: The last kind cannot be turned off

- **WHEN** only one kind remains on in the default list and the owner turns it off
- **THEN** the service rejects the change with "At least one kind must stay on."

#### Scenario: Guidance changes

- **WHEN** the owner edits a Settings kind's guidance after an item of it was posted
- **THEN** discovery shows the new guidance as a new version
- **AND** the existing item keeps its stored version

### Requirement: Return a board to the default kinds list

A credential that may set a board's kinds SHALL be able to remove the board's own list so the board follows the default list again. A following board's configured kinds SHALL be the default list, so it SHALL offer kinds the owner adds later in Settings and SHALL stop offering kinds the owner deletes. Turned-off kinds SHALL stay hidden from discovery and posting on a following board. Resetting a board that already follows the default SHALL succeed and change nothing. Board settings reads SHALL report whether the board follows the default list.

#### Scenario: A reset board gains and loses Settings kinds

- **GIVEN** a board with its own list that omits a kind the owner added afterwards
- **WHEN** the board is returned to the default list
- **THEN** the board offers that kind
- **AND** a kind the owner adds later is offered too
- **AND** a kind the owner then deletes is no longer offered

#### Scenario: Turned-off kinds stay hidden after a reset

- **GIVEN** a board whose own list includes todo, and the owner turned todo off
- **WHEN** the board is returned to the default list
- **THEN** discovery does not list todo
- **AND** the configured list still names todo so turning it on restores it

### Requirement: Board archive

The service SHALL let a human principal with the respond grant, including a Decide browser session, or an administrator archive a board it can access. Agents and integrations SHALL be refused. A board with an external key SHALL be refused unless the embedding host allowed archiving host boards. Archiving SHALL keep the board's items, responses, history, members and settings, and every credential that could read, post to, answer or acknowledge on the board SHALL keep that access. Board reads and listings SHALL include archived boards with `archived: true` and the archive time. Archiving an archived board SHALL succeed without change.

A human, administrator, agent or integration that can access a board SHALL be able to unarchive it. Posting a new item to an archived board SHALL unarchive it in the same transaction. Each archive and each unarchive that changes the board SHALL record a board event with the operation, time, principal and reason.

#### Scenario: Owner archives a board

- **WHEN** a human reviewer archives a board with open items
- **THEN** the board lists as archived and its items remain readable and answerable
- **AND** a board event records the archive

#### Scenario: Agent cannot archive

- **WHEN** an agent or integration asks to archive a board
- **THEN** the service refuses it as forbidden and the board stays active

#### Scenario: Post unarchives

- **WHEN** an agent posts an item to an archived board
- **THEN** the post succeeds, the board is no longer archived and a board event records the unarchive

#### Scenario: Host board guard

- **WHEN** a human asks to archive a board that has an external key
- **THEN** the service refuses it unless the host allowed archiving host boards

### Requirement: A first post succeeds or says exactly what to change

A blocking action that carries a trigger SHALL post: the trigger is descriptive, the action does not wait for it, and the human is told now. A trigger on any other action or todo SHALL still mark it as waiting for that condition. Every rejection of a post or update SHALL name the field and the expected shape, such as `fields.blocking is required for kind action: true or false`, `unknown field severity: kind fyi takes no fields` or `subject is required: one line of text, at most 240 bytes`; the bare `invalid board operation` SHALL NOT be the whole message. Setting `fields.trigger_pending` to true on a blocking action SHALL be rejected with a message that says to set `fields.blocking` to false or leave `trigger_pending` out.

#### Scenario: A blocking action with a trigger

- **WHEN** an agent posts an action with `fields: {"blocking": true, "trigger": "Demo only"}`
- **THEN** the post succeeds, keeps the trigger text, is not marked as waiting, and needs the human's attention now

#### Scenario: A non-blocking action with a trigger

- **WHEN** an agent posts an action with `blocking: false` and a trigger
- **THEN** the item waits for the trigger

#### Scenario: A rejection names the field

- **WHEN** a post omits `fields.blocking` on an action
- **THEN** the error says `fields.blocking` is required and that it must be true or false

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

### Requirement: Store reply images with response history

The service SHALL validate response attachments against the submitting principal, board, item and expected revision. Only responses that deliver feedback SHALL accept attachments. An attachment SHALL count as comment content and SHALL NOT satisfy a required answer note. The service SHALL store image bytes in its SQLite database and bind them to the receipt atomically with the accepted response, event and notice. Unbound uploads SHALL expire after 24 hours and SHALL be reclaimed.

#### Scenario: A revision conflict prevents binding

- **WHEN** an action attempts to attach an image staged for an older item revision
- **THEN** the action creates no receipt or attachment binding and emits no notice

#### Scenario: Each action keeps its own outcome

- **WHEN** a batch contains a valid image reply and another action that attempts to use a different item’s upload
- **THEN** the valid reply commits with its image and the mismatched action is rejected

### Requirement: Clean up images with their feedback

Committed images SHALL remain available while their receipt and item remain, including after acknowledgment and reversible archive or hide. Redacting an authored comparison SHALL remove image bytes and descriptors for responses to revisions covered by its redaction cutoff and discard staged uploads for those revisions in the same transaction. A retry SHALL NOT restore a redacted attachment. Permanent deletion of the receipt, item or board SHALL remove its attachment bytes and references. Redaction and permanent deletion SHALL remove any cached MCP copy in the same transaction as the original.

#### Scenario: Redaction covers an older image reply

- **WHEN** a comparison redaction covers the revision answered with an image
- **THEN** the stored image and any cached MCP copy are removed and receipt reads and retries expose no descriptor for it
- **AND** images attached to feedback on later revisions remain available

#### Scenario: Remove a board permanently

- **WHEN** an authorized operation permanently deletes a board
- **THEN** its staged images, attached images, cached MCP copies and references are removed

### Requirement: Send an action back

The latest action preset SHALL let a human send an open action back with a reason made of at least one of a non-whitespace note, an annotation or a reply image. A response without one SHALL be rejected. The action SHALL stay unresolved in a `returned` state and record who sent it back, when, and the reason. It SHALL NOT be resolved or read as done. First-run setup actions SHALL NOT be sent back. A repeated action ID with the same request SHALL return the same receipt and change nothing. Agents and integrations SHALL NOT send actions back.

While sent back, the item SHALL NOT be attention-unread and SHALL be counted as `returned`, not as open, deferred or ready. A human comment SHALL leave it sent back. A human SHALL be able to mark it done. An assigned agent, integration or administrator SHALL be able to resolve it as done. An agent that authored or is assigned it, an integration or an administrator SHALL be able to dismiss it silently.

A sent-back action SHALL NOT be deferrable, so it stays in the agent's list. Sending back again SHALL NOT leave an earlier edit unread. Every human who can read the item SHALL be able to see the images in its current reason.

An authored edit that changes a sent-back action SHALL return it to open, unread and no longer deferred, remove the sent-back record and advance its revision. An identical update SHALL change nothing. An integration-only field update or a comparison redaction alone SHALL leave it sent back.

#### Scenario: A person sends an action back

- **WHEN** a human sends an open action back with a note
- **THEN** the item is unresolved in `returned` with that reason, is not attention-unread and counts only as returned

#### Scenario: No reason

- **WHEN** a send back has a blank note, no annotation and no image
- **THEN** it is rejected and the action stays open with no notice

#### Scenario: The agent rewrites it

- **WHEN** the authoring agent edits a sent-back action
- **THEN** it is open and unread again without the sent-back record

#### Scenario: The person changes their mind

- **WHEN** a human marks a sent-back action done
- **THEN** it resolves as done

#### Scenario: The agent replaces it

- **WHEN** the authoring agent dismisses a sent-back action
- **THEN** it closes as dismissed, not done, and no notice is created

### Requirement: Open actions gain send back

Opening an existing database SHALL move every unresolved built-in action pinned to version 1 to version 2 without changing its revision, content, state or read state. Resolved actions SHALL keep their version. An unresolved version 1 action imported later SHALL be stored as version 2.

#### Scenario: An action posted before the upgrade

- **WHEN** a database holding an open version 1 action is opened
- **THEN** the action can be sent back and keeps its revision

### Requirement: Send a todo back

The latest todo preset SHALL let a human send an open todo back with a reason, under the same rules as an action: at least one of a non-whitespace note, an annotation or a reply image, no first-run setup todos, no agents or integrations, and a retry with the same action ID returns the same receipt. The todo SHALL stay unresolved in a `returned` state with the reason recorded, counted as `returned` and not as open, deferred or ready, not attention-unread and not deferrable. Sending it back SHALL clear a deferral. A started todo SHALL NOT be sent back.

From `returned`, a human SHALL be able to mark it done, drop it, start it or comment on it. Starting it SHALL remove the sent-back record and leave the todo started. Agents and integrations SHALL be able to mark it done or dropped as they can an open todo, and an agent that authored or is assigned it, an integration or an administrator SHALL be able to dismiss it silently. An authored edit that changes it SHALL return it to open and unread, as for an action.

#### Scenario: A person sends a todo back

- **WHEN** a human sends an open todo back with a note
- **THEN** it is unresolved in `returned` with that reason, was not started and counts only as returned

#### Scenario: The agent rewrites it

- **WHEN** the authoring agent edits a sent-back todo
- **THEN** it is open and unread again without the sent-back record

#### Scenario: The person says to go ahead after all

- **WHEN** a human starts a sent-back todo
- **THEN** it is started and no longer sent back

#### Scenario: The agent withdraws it

- **WHEN** the authoring agent dismisses a sent-back todo
- **THEN** it closes as dismissed, not done, and no notice is created

#### Scenario: A started todo

- **WHEN** a human tries to send back a started todo
- **THEN** the request is rejected and the todo stays started

### Requirement: Open todos gain send back

Opening an existing database SHALL move every unresolved built-in todo pinned to an earlier version to the latest version without changing its revision, content, state or read state. Resolved todos SHALL keep their version. An unresolved earlier-version todo imported later SHALL be stored at the latest version.

#### Scenario: A todo posted before the upgrade

- **WHEN** a database holding an open earlier-version todo is opened
- **THEN** the todo can be sent back and keeps its revision

