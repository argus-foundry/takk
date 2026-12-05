# Board integration specification

## Purpose

Let embedded and standalone consumers manage board hierarchies, migrate history, and serve scoped browser review through a reverse proxy.
## Requirements
### Requirement: Integration board metadata

REST and the Go client SHALL expose board metadata including a namespace-unique optional external key, optional parent board ID, sort order, title and hidden flag. Administrators and integrations SHALL be able to create or retrieve a board by key and update metadata. Parents SHALL be existing boards in the namespace and the child SHALL never appear in its own ancestry.

#### Scenario: Synchronize a roster

- **WHEN** an integration retries a keyed create and updates the board title, parent, sort order and visibility
- **THEN** the same board ID and the updated metadata appear in the boards list
- **AND** a missing parent or cyclic relationship is rejected

### Requirement: Counts and delivery across boards

REST and the Go client SHALL return open, deferred, closed, unread attention and ready counts with per-kind counts for requested boards or all accessible boards. Ready SHALL count open, non-deferred items without a pending trigger independently of read state. Administrators and integrations SHALL be able to list and acknowledge their inbox without selecting a board and read events across accessible boards. Notices and events SHALL identify their board. Notice feedback SHALL provide the actor's display name and retain the existing summary.

#### Scenario: Monitor several boards

- **WHEN** an integration reads counts, events and inbox without selecting a board
- **THEN** the response covers its accessible boards and it can acknowledge notice IDs from several boards together
- **AND** ready counts include read items and exclude pending triggers, deferred items and closed items

### Requirement: Import board history

REST and the Go client SHALL let an administrator import an atomic batch preserving explicit positive IDs, kind versions, content and fields, timestamps, state and terminal status, outcomes, resolver and source resolver role, resolution note and choice, read state, deferred and started timestamps, annotations and receipts. Retrying an identical import SHALL return the existing item. A differing payload for the same ID SHALL report a conflict identifying that ID. New item allocation SHALL continue above the imported IDs. Import SHALL produce no notices and preserve the supplied read state.

#### Scenario: Migrate with retries

- **WHEN** an administrator imports history and repeats the same batch
- **THEN** both calls return the same items and history, the inbox is unchanged and a later post gets a higher ID
- **AND** a conflicting retry leaves the batch unchanged and identifies the conflicting item

### Requirement: Integration-only kind fields

A versioned kind definition SHALL support fields writable only by administrators or integrations and JSON data up to 64 KiB. REST and the Go client SHALL expose the field definition and enforce access for writes.

#### Scenario: Share task evidence

- **WHEN** an integration writes protected fields and a human attempts to change one
- **THEN** authorized readers see the data and the human write is refused

### Requirement: Proxied human review

Human tickets SHALL support at least 256 boards by default with the limit configurable by the embedder. REST and the Go client SHALL accept an optional return link and expose it on the current session. Decide SHALL show the link. Embed options and standalone configuration SHALL accept trusted browser origins. A browser session SHALL work over the existing Decide and API paths through a proxy and reject cross-origin requests outside its bound origin.

#### Scenario: Review through a trusted proxy

- **WHEN** a ticket with a return link is exchanged and used on a configured HTTP or HTTPS origin
- **THEN** the session cookie authenticates the API requests and Decide displays the return link
- **AND** a request from a different untrusted origin is refused

### Requirement: Cross-board retention gaps

A resumed cross-board event stream SHALL signal resnapshot if a newly advanced retention floor on any accessible board exceeds the cursor position. An initial scan SHALL be able to page through events retained when it starts.

#### Scenario: A quiet board prunes behind a busy board's floor

- **WHEN** a quiet board prunes events past a reader's cursor after the scan starts
- **THEN** the next page signals resnapshot even if another board already has a higher floor

### Requirement: Retired item identities

Automatically allocated item IDs SHALL increment above the largest item ID recorded since allocation tracking began. Deleting an item SHALL retire its ID so later posts or imports cannot reuse it. An administrator may import an unused ID below the allocation high-water mark.

#### Scenario: Remove demo items

- **WHEN** deleting a demo removes the current highest item ID
- **THEN** a new item gets a higher ID and importing the removed ID reports a conflict

### Requirement: Explicit proxy forwarding trust

Forwarded origin headers SHALL be ignored by default. An embedder or operator MAY opt in to forwarded host and scheme handling for canonical origins listed in the trusted allowlist. Startup SHALL reject noncanonical entries such as default-port suffixes or uppercase hosts.

#### Scenario: Spoofed forwarding by a direct client

- **WHEN** a client sends forwarded origin headers with forwarding disabled
- **THEN** the headers do not authorize exchanging its ticket

#### Scenario: Invalid configured origin

- **WHEN** the allowlist contains an origin the browser would normalize, such as `https://BOARD.test:443`
- **THEN** configuration fails validation

### Requirement: Integration item mutations

REST and the Go client SHALL allow administrators and integrations authorized to edit an item to re-kind it while it remains open, unstarted and in the pinned kind's initial state. The target kind SHALL be enabled on the board, pin its latest definition and validate the complete replacement fields. Those callers SHALL be able to force a refresh even with identical content. Both operations SHALL check the expected revision, bump authored revision and timestamp once, clear read, emit an updated event and create no notice. Re-kind SHALL preserve ID, creation time and deferral.

#### Scenario: Convert or refresh an item

- **WHEN** an authorized writer re-kinds or forces a refresh at the current revision
- **THEN** readers see one new authored revision and no notice
- **AND** re-kind rejects a started item or a target enabled only on another board

#### Scenario: An integration cannot edit another author's item

- **WHEN** an integration without board management or item edit permission sends a kind or forced refresh patch with new content
- **THEN** the service rejects the patch and leaves the current content and revision intact

### Requirement: Revision-neutral integration fields

REST and the Go client SHALL let an administrator or integration update only declared integration-only fields of an open item using the expected authored revision and storage generation. Evidence writes SHALL emit an updated event on change and preserve authored revision, updated timestamp, read state and draft validity. They SHALL generate no notice. Writes that change protected fields SHALL advance the storage generation, including a normal edit, migration or terminal patch. Normal edits and terminal patches by an administrator or integration SHALL check a supplied expected storage generation.

#### Scenario: Two evidence writers observe the same revision

- **WHEN** competing writers submit different evidence from the same storage generation
- **THEN** the first changes the fields and the second gets a conflict
- **AND** a response drafted at that authored revision remains valid

#### Scenario: Evidence races a normal edit

- **WHEN** an evidence update changes a protected field before a normal edit submits its storage generation
- **THEN** the edit using the superseded generation conflicts without overwriting evidence

### Requirement: Role-aware terminal transitions

The latest decision and FYI presets SHALL support dismissal through REST and the Go client by a human, agent, integration or administrator, accepting an optional note through 64 KiB. Agents SHALL be able to dismiss only decisions they authored or are assigned. Human decision dismissal SHALL produce feedback, including for an empty note. Other decision dismissals and all FYI dismissals SHALL be silent. A close SHALL advance authored revision and timestamp, retain read state, record resolver role and emit an event. The latest todo preset SHALL allow a started item to be completed or dropped by administrators, integrations and agents who authored the item or are assigned to it. Human completion or drop of a started todo SHALL be rejected. Older preset versions SHALL keep their transitions. Action and todo feedback SHALL retain its existing delivery behavior. An authorized administrator or integration SHALL be able to patch declared integration-only fields in the same CAS as an eligible terminal transition and optionally check the storage generation. A custom kind SHALL be able to require drop feedback and suppress notices for selected roles. Terminal fields SHALL survive restart and import.

#### Scenario: Close with role and fields

- **WHEN** a non-human closes a started todo or atomically closes a custom task with an authorized field patch
- **THEN** the close and fields persist in one revision with the authenticated role and delivery prescribed by the transition
- **AND** a rejected revision or invalid patch leaves the item open

#### Scenario: An unrelated agent tries to close a decision or started todo

- **WHEN** an agent with board access attempts to close a decision or started todo they neither authored nor are assigned
- **THEN** the transition is forbidden and no notice is emitted

### Requirement: Audited human relay and frozen receipts

REST and the Go client SHALL support an explicit relay for the registered human on responses and attention actions, available to administrators and integrations with response and delegation grants. Relay SHALL use human authorization and receipt identity and persist the authenticated relay for audit. A response receipt SHALL freeze the original revision and timestamp and return both on retry.

#### Scenario: Retry through a different path

- **WHEN** an authorized relay writes an action for the registered human and that human retries the same action directly
- **THEN** both calls return the original receipt in the human namespace and one notice at most
- **AND** the audit identifies the relay and human transition restrictions apply

#### Scenario: A relay lacks delegation or board access

- **WHEN** an agent or an integration without delegation attempts to relay, or an authorized relayer targets a non-human or a human without access to the board
- **THEN** the request is forbidden without changing the item

### Requirement: Start following at the current event head

REST and the Go client SHALL expose an opaque current event cursor without reading event history. Explicit board and cross-board scopes SHALL use the same authentication and visibility rules as the event stream. A cursor SHALL observe committed event sequence and retention metadata together.

#### Scenario: A write races the head read

- **WHEN** an authorized client reads the head while a write commits
- **THEN** the cursor includes the write or the next event pages deliver it once
- **AND** every later event appears once as the client advances the cursor, subject to the existing event retention rules

#### Scenario: A scoped session reads the event head

- **WHEN** a human session requests the head for an allowed board, a different board, or the cross-board scope
- **THEN** only the allowed board request returns a cursor

### Requirement: Page through recent finished items

REST and the Go client SHALL support an opt-in board item order that returns only terminal items by terminal timestamp descending and item ID descending. The query SHALL support a bounded limit, kind inclusion and exclusion, and opaque cursor pagination using indexed traversal. The query SHALL apply the existing board visibility rules and SHALL omit whole-board counts to avoid scanning unrelated items. Existing item requests SHALL retain their current representation and behavior.

A continuation cursor SHALL be valid only for the same board and kind, excluded kind, and state filters. A backward clock step can place a newly finished item below an issued cursor.

#### Scenario: Filter and page through finished history

- **WHEN** a caller requests recent terminal items, excludes Task, and advances the returned cursor
- **THEN** only matching terminal items appear from newest to oldest with higher IDs first for equal finish times
- **AND** a page with no further matches omits a continuation cursor

#### Scenario: Continue with different filters

- **WHEN** a caller reuses a continuation cursor with a different kind, excluded kind, or state
- **THEN** the API rejects the request with HTTP 400

#### Scenario: Read history outside a session scope

- **WHEN** a scoped human session requests recent terminal items on a board it cannot see
- **THEN** the API rejects the request using the existing board visibility rules

### Requirement: Request-time human board visibility

Human credentials SHALL have access only to boards that are both authorized by their existing scope and membership and currently visible. Board operations and board-scoped item reads, item writes, receipts, counts, and delivery SHALL enforce this check at request time. Collection operations SHALL omit hidden boards. A request targeting a hidden board SHALL receive the existing out-of-scope error, which is 404 on item-ID routes and 403 on board-scoped routes. Administrator and integration credentials SHALL retain their existing permissions on hidden boards, including privileged operations that check a target principal's membership.

#### Scenario: Hide a board after issuing a review session

- **WHEN** a board in a valid human session's scope becomes hidden
- **THEN** direct board and item reads, item lists, response and attention mutations, explicitly requested counts, and permitted board-scoped delivery requests are rejected as out of scope
- **AND** aggregate board lists and counts omit the board
- **AND** administrators and authorized integrations can still read it

#### Scenario: Restore visibility

- **WHEN** the board becomes visible again while the session and its original board access remain valid
- **THEN** the same session can read and respond on the board

#### Scenario: Hide a board between ticket mint and exchange

- **WHEN** every board authorized by a human review ticket is hidden before exchange
- **THEN** exchange is forbidden
- **AND** an attempt to mint a new review ticket for a hidden board is forbidden

#### Scenario: Assign work on a hidden board

- **WHEN** an administrator assigns an item to a human board member or issues that member a scoped bearer token while a board is hidden
- **THEN** the administrative operation succeeds
- **AND** the member's credential is denied access to the board until it is visible again

### Requirement: Hosts return boards to the default kinds list

The Go client SHALL expose `ResetBoardKinds`, which sends `follows_default` true, and SHALL report `FollowsDefault` on board settings reads. `SetBoardSettings` SHALL always send an explicit list and SHALL NOT reset. Release notes SHALL tell hosts that pinned lists at board creation how to reset those boards.

#### Scenario: A host resets boards it pinned

- **WHEN** a host calls `ResetBoardKinds` for a board it gave an explicit list
- **THEN** the returned settings have `FollowsDefault` true
- **AND** the board offers kinds the owner adds in Settings afterwards

