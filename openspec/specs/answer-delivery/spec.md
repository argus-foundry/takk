# answer-delivery Specification

## Purpose

Define durable feedback notices, agent inbox acknowledgment, wake claims and cursor-based recovery.
## Requirements
### Requirement: Atomic and bounded notices

The service SHALL persist eligible response changes, receipts, events and inbox entries in one transaction. It SHALL produce at most one summary per accepted board batch, distinguish open comments from resolved answers, omit silent actions as feedback and scope content to that board. Summaries SHALL be bounded and include durable pointers for full feedback that does not fit.

#### Scenario: A mixed batch commits before a crash

- **WHEN** Two comments and a silent dismissal commit, then the service exits before live delivery
- **THEN** One pending summary survives with the comments only, and the dismissal is reflected in board state

#### Scenario: Full feedback exceeds the summary budget

- **WHEN** Several accepted answers contain long notes and annotations
- **THEN** The bounded summary links to full feedback recoverable from authorized receipts

### Requirement: Scoped replay and acknowledgment

The service SHALL offer bounded event polling and at-least-once replay using opaque ordered cursors and stable event IDs. A retention gap SHALL explicitly request a resnapshot. Recipient inbox notices SHALL survive restarts and feed retention until explicitly acknowledged. Acknowledgment SHALL affect only the authorized consumer or explicitly handled entries.

`board_answers` SHALL return board events and their cursor, continuation and resnapshot flags together with the caller's pending notices. The cursor SHALL advance only event replay. `board_acknowledge` SHALL clear explicitly handled notice IDs, and `board_receipt` SHALL recover full authorized feedback by its receipt reference. A poll SHALL return immediately by default. An optional integer wait from zero to 30 seconds SHALL return when events, pending notices or a retention gap are available, or when the deadline expires. Requests outside the supported wait range SHALL be rejected.

#### Scenario: An offline agent resumes after retention expires

- **WHEN** Its event cursor predates retained events and it has an unacknowledged answer
- **THEN** The event feed requires a resnapshot and its answer remains in the inbox

#### Scenario: Only one notice was handled

- **WHEN** An agent acknowledges one of two pending notices
- **THEN** That notice is cleared for the agent and the other remains pending

#### Scenario: An agent waits at the event head

- **WHEN** It polls with the current cursor and a positive wait and a human response arrives
- **THEN** The poll returns the new feedback and leaves it pending until acknowledged

#### Scenario: An idle poll expires

- **WHEN** No new event or pending notice becomes available during the requested wait
- **THEN** The poll returns empty lists and the current cursor

### Requirement: Claude Code idle wake

The Claude Code plugin SHALL bundle MCP configuration, board skills and a mod with a counts band, inline pane and `/takk` commands. Bare `/takk` and `/takk open` SHALL open Decide, `/takk status` SHALL show the item snapshot, and the band SHALL show a clickable view-board action that runs the same open path while the board is reachable and the plugin is enabled. Until the first board check answers, the band SHALL show a neutral "connecting…" in place of the counts and SHALL NOT show the offline badge; until then the mod SHALL retry about once a second, so connecting ends within about a second of the board being ready, and the board counts as offline only after ten seconds of failed checks, or after any failure once a check has answered. A start that takes more than five seconds SHALL log how long it took, how many checks it needed and the last failure's message, without any URL or credential. A project that has no board credential yet (the first board tool call registers one) SHALL show a neutral "not set up for this project yet" in place of the counts, never connecting or offline, and the mod SHALL pick up the board as soon as the credential exists. The view-board action SHALL stay available while connecting and while not set up. The mod SHALL use bounded single-flight polling and backoff. It SHALL coalesce wakes, fence stale callbacks after restart or reload, and submit a fixed fetch hint only at an idle, empty composer with no modal or queued human input. Wake attempts MUST NOT acknowledge feedback or include human-authored prompt text.

The service SHALL persist wake claims scoped to the notice recipient and board. A claim SHALL survive restarts and remain separate from acknowledgment. A mod that knows its hint did not enter the session SHALL be able to release its own claim. An uncertain attempt SHALL leave its claim in place and its notice pending for the next pull.

#### Scenario: The human is typing when an answer arrives

- **WHEN** A poll returns a pending answer while the composer contains input
- **THEN** The mod preserves the input and waits until the composer can safely receive a fixed hint

#### Scenario: One answer is polled repeatedly

- **WHEN** A pending notice stays unacknowledged across several polls
- **THEN** The mod wakes the session at most once for that notice ID and leaves acknowledgment to the agent

#### Scenario: A reload races a poll

- **WHEN** An old poll returns after a new mod instance starts
- **THEN** The stale callback cannot submit a hint and the answer remains recoverable

#### Scenario: The host reports that it is waiting for the human

- **WHEN** The composer is empty but the host reports a dialog or other required input
- **THEN** The mod keeps feedback pending and does not submit a hint

#### Scenario: Two mod instances race to wake the same recipient

- **WHEN** Both instances poll the same pending notice and claim it before submitting a hint
- **THEN** At most one instance can claim the notice and the original notice remains pending until the recipient acknowledges it

#### Scenario: The human runs the open command

- **WHEN** the human runs `/takk`, `/takk open` or presses the band's view-board action
- **THEN** the mod opens Decide through the CLI or, in the desktop app, its browser pane, reports only whether Decide opened, and never shows or logs the review link.

#### Scenario: The board is unreachable or the plugin is disabled

- **WHEN** the band renders while the board is unreachable or the plugin is disabled
- **THEN** it shows no view-board action.

#### Scenario: A fresh session before the board answers

- **WHEN** a session starts and no board check has answered yet
- **THEN** the band shows a dimmed connecting state and the view-board action, with no counts and no offline badge

#### Scenario: A slow first start

- **WHEN** the early checks fail and a later one succeeds within ten seconds
- **THEN** the band never shows the offline badge and shows counts within about a second of the board being ready

#### Scenario: The board stays unreachable

- **WHEN** every check fails for ten seconds
- **THEN** the band shows the offline badge and keeps retrying

#### Scenario: A project with no credential yet

- **WHEN** the board check fails because the project has no board credential, however long it has been
- **THEN** the band shows "not set up for this project yet" and the view-board action, with no counts, no connecting and no offline badge

### Requirement: Host-neutral pull

The board skill SHALL teach on-demand and turn-end checking and acknowledgment through MCP. Supported hooks SHALL request the same check. Standalone Codex and other pull clients SHALL retain their ordinary launch flow and recover durable answers on their next pull.

#### Scenario: An idle standalone Codex session gets an answer

- **WHEN** The session is inactive when the human responds
- **THEN** The next MCP pull returns the answer with its stable notice ID

### Requirement: Open Decide in the desktop browser pane

When the owner has turned on the desktop browser pane in Settings, the session draws on the Claude desktop app and its built-in browser MCP server is connected, the open action (bare `/takk`, `/takk open` and the band's view-board action) SHALL obtain a one-use review link from the CLI without opening a browser, using `open --print --pane`, which prints a link only while the setting is on and SHALL open it in the browser pane through the server's `preview_start` tool. The mod SHALL hold the link only in memory and SHALL NOT place it in the band, a toast, a command reply, the transcript or a log. The mod SHALL NOT treat a successful `preview_start` as success. It SHALL require the pane's tab-listing tool before opening anything, reuse an already open Decide tab on the same origin instead of opening another, and find the new tab among the listed tabs by any id spelling, allowing for a short delay before it is listed, and wait up to about ten seconds for the tab's one-use ticket to leave its address bar and for the page to render. A tab that does not get there SHALL be closed, or blanked if it cannot be closed, so no live ticket stays in the pane, and the mod SHALL fall back to the CLI's own open path. When the mod falls back after the pane was wanted, the reply SHALL say briefly and in non-secret terms why the pane was not used, and the mod SHALL write that reason, without the link, to the debug log; a pane that is simply off SHALL fall back without comment. The pane lives in a side panel the person controls, so no tool can bring it on screen: when the tab list says the pane is hidden or not open, the mod SHALL leave Decide open in the pane, SHALL NOT open the external browser, and SHALL reply that Decide is open in the Browser pane and to press Cmd+Shift+B (Ctrl+Shift+B on Windows) to show it; the external browser is for real failures only (the page did not load, the tab is gone or the link is refused). The mod SHALL write the sentence the browser ended its tab list with (links removed) to the debug log. When the page does not load, the mod SHALL log, before closing the tab, each request's path and status and the first console lines, with every link reduced to its path. The link the pane receives SHALL point at the managed server's own loopback address (`localhost` with the server's real port), never the preferred domain name and whether or not a domain, a proxy or the server's own certificate is configured (a certificate keeps the scheme, at the same loopback name), because the pane blocks a domain page's subresources; the one-use ticket and session apply at that origin exactly as at the preferred one, and the external browser keeps the preferred origin. The mod SHALL refuse any pane link that is not at a host the pane loads local pages from (`localhost`, `127.0.0.1`, `[::1]`, `*.localhost` or `*.test`, a rule inferred from the pane blocking other hosts' subresources) before it touches the browser, fall back with a reason that the CLI is older than the plugin, log the refused host name (never the path or ticket), and never show that link. When the tab list says the browser is not open (`browserOpen` false), the pane counts as not open. The mod SHALL read the tab list from pretty-printed or lightly wrapped JSON text, SHALL treat any object that names a tab id as a tab, and SHALL read a tab's address from any field that names a URL (for example `url` or `tabUrl`). The mod SHALL treat the tab as closed only after three consecutive tab listings without it, SHALL follow the tab if the pane renumbers it by finding the one new Decide tab by address, and SHALL ignore a second press of the same open while one is running. When it gives up because the tab was closed or the page did not load, the mod SHALL log the same masked structure plus the masked format of the id it looked for and the ids it saw. When no new tab can be found, the mod SHALL also log the masked structure of the browser's replies (key names, types, lengths and id formats, never a URL, ticket, title or tab content). The mod SHALL claim success only after that check, and a successful open SHALL say nothing at all: no command reply text, no toast and no transcript line. Every diagnostic (the pane's visibility wording, tab-list structure, page report, refused host and fallback reason) SHALL go to the debug log only (`ui.log` with `to: debug`), never the transcript; the only text the person sees is the one plain sentence for a hidden or closed pane, or for a failed open. If any step fails, including the setting being off or unreadable (which SHALL mean off and SHALL NOT touch the browser server), a missing desktop surface, an unavailable browser server, a refused or failed call or a CLI failure, the mod SHALL fall back to the CLI's own open path. Terminal-only sessions SHALL use the CLI open path unchanged.

#### Scenario: Open in the desktop app

- **WHEN** the human runs `/takk` in a desktop session whose browser server is connected and the setting is on
- **THEN** the mod calls `preview_start` with the review link from the CLI and says nothing, because Decide appearing in the pane is the confirmation

#### Scenario: The browser pane cannot be used

- **WHEN** the browser server is missing, refuses the call or returns an error
- **THEN** the mod runs the CLI open path and reports its outcome without the link

#### Scenario: Terminal session

- **WHEN** the session has only the terminal surface
- **THEN** the mod runs the CLI open path and never calls the browser server

#### Scenario: The setting is off or cannot be read

- **WHEN** the setting is off (the default) or the CLI cannot read it
- **THEN** the mod opens Decide in the external browser through the CLI open path and never connects to or calls the browser server

#### Scenario: The tab never loads

- **WHEN** the pane tab keeps the ticket in its address bar or never draws past its loading placeholder for the whole wait
- **THEN** the mod closes the tab, opens Decide in the external browser, and reports only that outcome

#### Scenario: A Decide tab is already open

- **WHEN** the pane already shows a Decide tab on the same origin
- **THEN** the mod navigates that tab to the fresh link and opens no new tab

#### Scenario: The pane cannot be verified

- **WHEN** the browser server does not offer the tab-listing tool or it fails
- **THEN** the mod opens no pane tab and uses the external browser

#### Scenario: The pane falls back

- **WHEN** the pane was turned on but the page did not load
- **THEN** the reply says the desktop pane could not be opened and why, in words with no link or ticket, and the same reason is written to the debug log

#### Scenario: Tab ids are not numbers

- **WHEN** the browser server names tabs with non-numeric ids
- **THEN** the mod still finds, verifies and cleans up the tab

#### Scenario: The new tab is listed late

- **WHEN** the new tab appears in the tab list a moment after `preview_start` returns
- **THEN** the mod finds it and opens the pane

#### Scenario: The pane renumbers the tab

- **WHEN** the tab's id changes after the ticket redirect
- **THEN** the mod follows the new id and still verifies and opens the pane

#### Scenario: The tab is really gone

- **WHEN** three consecutive tab listings do not include the tab
- **THEN** the mod falls back, says the tab was closed, and logs the masked tab-list structure and id formats

#### Scenario: Two presses of the same open

- **WHEN** a second press arrives while the first open is still running
- **THEN** the second does nothing and only one fallback message appears

#### Scenario: The browser names the address tabUrl

- **WHEN** the tab list is pretty-printed JSON whose tabs carry letter-only ids and a `tabUrl` field
- **THEN** the mod reads every tab, finds or reuses the Decide tab by address, and opens the pane

#### Scenario: A displayed pane

- **WHEN** the page loads in the pane and the tab list says the pane is displayed (or says nothing the mod recognizes)
- **THEN** the open produces no reply text, toast or transcript line, and the visibility wording appears only in the debug log

#### Scenario: The pane is hidden

- **WHEN** the page loads in the pane but the tab list says the pane is hidden
- **THEN** the reply is exactly one sentence saying Decide is open in the Browser pane and to press Cmd+Shift+B, nothing else reaches the transcript, and the external browser does not open

#### Scenario: The page never loads

- **WHEN** the ticket stays in the address bar for ten seconds
- **THEN** the mod logs each request path with its status and the first console lines before closing the tab, with no host, query or fragment

#### Scenario: The pane link uses the loopback address

- **WHEN** the pane setting is on and the preferred origin is the domain
- **THEN** `open --print --pane` prints a link at `http://localhost:<server port>/decide` whose ticket signs in at that origin, while `open --print` keeps the domain link

#### Scenario: The browser reports it is not open

- **WHEN** the tab list's `browserOpen` is false
- **THEN** the mod treats the pane as not open, gives the same reply as for a hidden pane, and does not open the external browser

#### Scenario: A domain is configured

- **WHEN** the preferred origin is the domain, or the server has its own certificate
- **THEN** the pane link is still at `localhost` with the server's port

#### Scenario: An older CLI returns the domain link

- **WHEN** the CLI prints a link that is not at a loopback host
- **THEN** the mod falls back to the external browser, says the CLI is older than the plugin and to update takk, never calls the browser server, and shows no link

#### Scenario: A local-development name

- **WHEN** the CLI's link is at a `*.localhost` or `*.test` host
- **THEN** the mod opens it in the pane

### Requirement: Deliver redaction invalidations without authored text

A redaction that changes stored history SHALL emit a content-free item invalidation in the same transaction, including when its authored revision stays the same. Events SHALL continue to carry metadata only. Persisted notice summaries SHALL omit subjects copied from redacted revisions of the affected item. Redaction SHALL preserve notice IDs, references, delivery and acknowledgment state, and unaffected entries in notices for mixed batches.

#### Scenario: A pending notice quotes an old subject

- **WHEN** a pending notice contains a subject from a revision covered by redaction
- **THEN** a subsequent poll returns the same notice ID and receipt reference without the redacted subject
- **AND** unrelated entries in the same notice continue to be delivered

#### Scenario: Redaction is the only change

- **WHEN** a caller polls after redaction alone
- **THEN** the cursor can advance past an item invalidation containing no previous content

### Requirement: Reference reply images in bounded notices

For accepted feedback with images the notice and structured receipt reference SHALL indicate the image count. Notices and events SHALL omit image bytes. Full attachment descriptors SHALL be recoverable through the authorized receipt independently of event retention and acknowledgment. Descriptors SHALL report the original verified media type and stored byte size. Redaction SHALL remove covered image counts while preserving the notice ID, receipt reference, acknowledgment state and unaffected feedback.

#### Scenario: An offline agent returns after the event window

- **WHEN** an agent polls with a retained pending notice for an image reply whose events have expired
- **THEN** the notice points to the receipt and its images, which remain available to the recipient

#### Scenario: Read metadata for an image with a derived copy

- **WHEN** a caller reads the receipt after MCP has derived a smaller copy
- **THEN** the attachment descriptor retains the original media type and byte size

#### Scenario: Redact one image reply in a mixed notice

- **WHEN** a pending notice includes image replies on two items and only one is covered by redaction
- **THEN** a later poll has the same notice ID and receipt references, with an image count only for the unaffected reply

### Requirement: Say that an action was sent back

The notice for a send back SHALL use the result `sent_back` and SHALL state that the action was sent back and was not done, give the reason within the notice bounds, and say that the action waits for the agent. A later comment on a sent-back action SHALL say it is still sent back.

#### Scenario: The agent reads the notice

- **WHEN** a human sends an action back with a note
- **THEN** the pending notice has result `sent_back`, says the action was not done and includes the note

### Requirement: Claude Code band open count

The "open" number in the Claude Code plugin's band and pane SHALL count only open items waiting on the person: it SHALL leave out deferred and sent-back items, todos, actions waiting on a trigger, and items of custom kinds the board defines as quiet. When that number is zero while actions are waiting on a trigger, the band and pane SHALL also say how many are waiting and SHALL NOT say only that nothing is open.

#### Scenario: A board with todos and a quiet custom kind

- **WHEN** a board has two open decisions, three todos and one item of a quiet custom kind
- **THEN** the band says 2 open

#### Scenario: Only todos remain

- **WHEN** a board's only open items are todos
- **THEN** the band says 0 open

#### Scenario: Only waiting actions remain

- **WHEN** a board's only open items are two actions with pending triggers
- **THEN** the band says 0 ready and 2 waiting

### Requirement: Say that a todo was sent back

The notice for a sent-back todo SHALL follow the action send back notice, and SHALL name the item as a todo that was not started and not done.

#### Scenario: The agent reads the notice

- **WHEN** a human sends a todo back with a note
- **THEN** the pending notice has result `sent_back`, says the todo was not done and includes the note

