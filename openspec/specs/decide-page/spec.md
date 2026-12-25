# decide-page Specification

## Purpose

Define the browser review session and how people inspect items, draft responses and recover interrupted submissions.
## Requirements
### Requirement: Scoped human review

The service SHALL serve a data-free `/decide` shell independently of agent clients. It SHALL temporarily redirect GET and HEAD requests for `/` and `/decide/` to the origin-relative `/decide` path, preserving the original query string. Redirects SHALL be non-cacheable and suppress referrer disclosure. The page SHALL remove the fragment from the address bar and history before its first network request for board data and exchange a short-lived, single-use ticket for a same-origin, expiring board-scoped session. Session credentials SHALL stay in the service's HTTP-only cookie. Protected responses SHALL be non-cacheable, and cookie-authenticated mutations SHALL require Origin and CSRF checks. Board and item URL selection SHALL grant no access. On expiration or revocation the page SHALL keep written drafts recoverable and explain how to reopen a review session. It SHALL make requests only to its own origin. On a local board hostname, the unavailable session screen and address setup completion FYI SHALL give the command to print a fresh one-use link for the configured origin. The whole-page empty state SHALL offer the same copyable example prompt as the first-post walkthrough.

#### Scenario: Open the advertised board address

- **WHEN** a client requests `/` or `/decide/` using GET or HEAD
- **THEN** it receives an origin-relative redirect to `/decide` with any query string preserved and no session credentials in the response

#### Scenario: Open the preferred domain for the first time

- **WHEN** a local reviewer visits the confirmed HTTPS hostname with only a localhost session
- **THEN** the page gives the command to print a fresh review link while withholding board data
- **AND** opening that link creates a scoped session on the HTTPS hostname

#### Scenario: Try posting from the empty state

- **WHEN** the reviewer has no visible boards and copies the sample prompt
- **THEN** the clipboard contains the same prompt as the first-post walkthrough for posting a sample decision or another enabled item kind

#### Scenario: A ticket is replayed

- **WHEN** a valid launch ticket has already been exchanged
- **THEN** a second exchange cannot create a session

#### Scenario: Access is revoked mid-session

- **WHEN** the human tries to read or answer after a board grant has been removed
- **THEN** the service denies access even if the browser session is still live and the page preserves written feedback for recovery

#### Scenario: Open the shell

- **WHEN** a client visits the page with a launch ticket
- **THEN** the ticket is removed before exchange and the page makes no third-party requests

#### Scenario: A host launcher reuses the open page

- **WHEN** a host replaces the open page's fragment with a fresh ticket and board or item focus
- **THEN** the page removes the fragment, waits for in-flight mutations before exchanging the ticket and applies the authorized focus while preserving drafts
- **AND** an unavailable session or blocked close offers the host return link when configured

### Requirement: Kind-driven review controls

The page SHALL display authorized fields and response actions using each item's pinned kind definition. Presets SHALL use dedicated cards. Structured decisions SHALL show selectable options, summaries, upsides, downsides, recommendations and an alternate choice with any configured required note. Free-text decisions SHALL require a note. The page SHALL NOT offer a bulk action that picks every recommendation; each recommended option is chosen on its own card. FYIs SHALL offer Comment, Dismiss and Comment and dismiss where permitted. A non-whitespace FYI comment SHALL queue Comment and clearing the text SHALL remove the implicit comment when there are no saved annotations. Actions and todos SHALL show applicable blocking, trigger and work state metadata and their permitted comment and work controls. A todo start SHALL leave the item open.

Custom kinds SHALL render labeled fields and authorized transitions, including a generic fallback for unsupported optional display hints. The page SHALL render user text as text nodes, supporting paragraphs, lists, bold, inline code and safe links. Command and trigger fields SHALL stay descriptive. HTTP(S) references SHALL exclude surrounding punctuation and SHALL remain plain text inside code spans. Copy path SHALL be available for renderable local paths and preserve the literal path.

#### Scenario: Reviewing a caller-defined kind

- **WHEN** a custom kind defines fields, an answer transition and an unsupported optional display hint
- **THEN** the page displays the fields with a generic fallback and offers the authorized answer control

#### Scenario: Hostile board text

- **WHEN** a subject, body, option or note contains HTML or a link with an unsafe scheme
- **THEN** the text is displayed literally, without executing markup or navigating to the scheme

#### Scenario: Start a todo with trigger metadata

- **WHEN** a human queues and submits an authorized start with trigger information
- **THEN** the item stays open, retains its trigger and displays its started state

#### Scenario: No bulk recommendation button

- **WHEN** a board has several undecided decisions with recommendations
- **THEN** the page shows no "Take the recommendations" button and the Shift+R shortcut does nothing, while pressing R on a focused card still picks that card's recommended option

### Requirement: Recoverable review

The page SHALL show current counts and distinguish open, deferred and historical items. It SHALL preserve drafts during transport errors and retain action IDs and immutable payloads, including annotations, for uncertain submissions. Both Submit buttons SHALL use the same queue and retry payloads. Submit SHALL freeze only queued actions across boards and tabs, request batches per owning board with expected revisions, and prevent duplicate concurrent submissions. For a partial batch the page SHALL show a sent and needs-attention count, mark affected cards and board and tab navigation, and retain failed input. Definitive revision conflicts SHALL clear the stale pending response, show current content and retain written feedback. Definitively closed items with undelivered written feedback SHALL remain copyable and SHALL NOT count as confirmation. Confirmed actions SHALL clear from the queue and SHALL NOT be resent. Accepted non-closing actions SHALL keep items open.

#### Scenario: A batch partially succeeds

- **WHEN** one answer commits and another conflicts because the item changed
- **THEN** the page records the successful outcome and preserves the conflicting answer draft for review

#### Scenario: The connection drops after save

- **WHEN** the browser receives no response to a batch it sent
- **THEN** it can retry the frozen submission with the same action IDs after a reload and recover the original receipts

#### Scenario: Submit and close

- **WHEN** every action in a Submit & close round is confirmed
- **THEN** the browser attempts to close and displays a sent confirmation if closing is unavailable

### Requirement: Board rail and tabs

The page SHALL present a desktop board rail and one selected board, and expose the same authorized board navigation in a phone drawer. The rail SHALL show aligned, accessible decision, FYI, action and todo counts and board-local attention indicators. Boards with unresolved items, including deferred items, and the selected board SHALL be visible. When supplied, generic parent and sort metadata SHALL preserve the source rail order and nesting, with empty ancestors appearing as headings. The page SHALL honor an authorized board and item focus, default to the first board with items waiting on the reviewer, then one with other non-deferred open items, then fall back to one with deferred items. A focused item SHALL open its tab and receive a visible focus cue. Empty boards SHALL have an empty state. A separate whole-page empty state SHALL be shown when there is no board to select. Preset tabs SHALL remain available at zero counts. When custom items exist, their controls SHALL remain reachable. Switching boards or tabs SHALL preserve drafts and queue state. Decisions SHALL appear in ID order, with blocking actions ahead of other actions.

An empty board is a board that is not archived and has no open items, counting deferred items as open. Empty boards other than the selected board SHALL be hidden by default. When any are hidden, the bottom of the rail, pinned to its lower edge even when the board list is short, and of the phone drawer SHALL show a quiet "Show empty boards" switch, not a board-shaped row, that carries the number of hidden boards and, when turned on, reveals them in place in their normal order and nesting. Turning it off hides them again. The switch and the Archived boards disclosure SHALL stay at that lower edge while the board list scrolls. The board list SHALL scroll in its own area above them, so no board row is ever drawn behind or below them, and their background SHALL be opaque. An expanded archived list SHALL scroll within a bounded height rather than push the switch away. Choosing a board SHALL keep the board list at its scroll position. The switch SHALL be a keyboard-operable control that exposes its on or off state to assistive technology, and the Archived boards disclosure SHALL sit directly above it. The expanded or collapsed state SHALL be remembered for the browser across boards and reloads, and the page SHALL default to collapsed when storage is unavailable. An ancestor heading SHALL stay visible when any descendant is visible, and N SHALL count only boards that are actually hidden, not empty ancestors shown as headings. A board SHALL stop counting as empty, and reappear, as soon as it has an open item.

#### Scenario: Selected board becomes empty

- **WHEN** the selected board loses its last unresolved item
- **THEN** the board stays selected and visible in the rail with zero counts

#### Scenario: Focus an FYI

- **WHEN** a launch identifies an authorized open FYI
- **THEN** its board and FYIs tab are selected and the item is highlighted

#### Scenario: Empty boards are folded

- **WHEN** the reviewer can see one board with an open item and two boards without open or deferred items
- **THEN** the rail lists the board with the item and shows a "Show empty boards" switch that is off and counts 2
- **AND** turning the switch on shows both boards in place with zero counts
- **AND** turning it off hides them again
- **AND** after a reload the rail stays expanded

#### Scenario: A post brings an empty board back

- **WHEN** an agent posts to a hidden empty board while Decide is open
- **THEN** the board appears in the rail with its count and the control's number drops by one

#### Scenario: The empty-boards switch sits at the bottom of a short rail

- **WHEN** the rail has few boards and some boards are hidden as empty
- **THEN** the "Show empty boards" switch sits at the bottom of the rail, not directly under the board list

#### Scenario: A long board list scrolls above the switch

- **WHEN** the desktop rail or the phone drawer lists more boards than fit
- **THEN** the switch stays at the bottom edge at every scroll position, with an opaque background
- **AND** no board row is drawn behind or below it
- **AND** the last board can be scrolled fully into view

#### Scenario: Many archived boards are opened

- **WHEN** the reviewer opens an Archived boards list longer than its space
- **THEN** that list scrolls on its own and the switch stays at the bottom edge

#### Scenario: A todos-only board comes first

- **WHEN** Decide opens without a board focus and the first board has only todos while a later one has a decision
- **THEN** the later board is selected

### Requirement: Queue controls and confirmation
The page SHALL expose Review queued, Copy responses, Submit and Submit & close when applicable. The Queued responses page SHALL start with a short plain description: answers chosen but not sent yet, agents see them when the person presses Submit, and each can be changed on its board or cleared to leave the item open. Review queued SHALL show only queued responses, grouped by board, with one status line per item and controls to revisit or remove queued responses. All required notes across boards and tabs SHALL be valid before submission. Submit SHALL stay on the selected board and tab, refresh counts and show the result in the submit result toast. Queue counts SHALL subtract only valid pending closures from the visible open snapshot.

#### Scenario: Required note in another tab

- **WHEN** an answer needs a note and the human switches tabs before supplying it
- **THEN** the answer remains in review and both Submit controls stay disabled until corrected or cleared

#### Scenario: The queued page explains itself

- **WHEN** the person opens Review queued
- **THEN** a short description under the Queued responses heading says the answers are not sent until Submit

### Requirement: Live updates and draft preservation

The page SHALL consume authenticated invalidations through the versioned events API and refresh the relevant snapshots on external changes. Refreshes SHALL preserve selected board and tab, scroll, active card, focused editor and typed text wherever the corresponding target remains valid. Stale drafts SHALL require reconfirmation against the new authored revision. Integration field updates that keep the authored revision SHALL refresh visible evidence without requiring draft reconfirmation. Removed or revoked items SHALL retain written notes and annotations in a copyable recovery disclosure. Interrupted event requests SHALL resume without duplicating actions. Clipboard rejection SHALL offer selectable copy text.

#### Scenario: An item arrives while the human writes a note

- **WHEN** the agent posts another item while an editor is focused
- **THEN** the new item and counts appear and the typed text, editor focus and selection are preserved

#### Scenario: Evidence updates while a response is queued

- **WHEN** an integration updates evidence at the current authored revision of an item with a queued response
- **THEN** the fresh evidence appears and the queued response remains selected

### Requirement: Text annotations

The page SHALL allow highlights, deletion suggestions and comments on eligible text in preset cards through a selection toolbar and keyboard path. Desktop SHALL expose an annotation sidebar and phone SHALL expose an annotation sheet. Eligible range text SHALL use the canonical rendered projection shared with the server, preserve UTF-16 offsets and contextual quote text, and respect server byte and count limits. Overlapping marks SHALL retain each annotation and removing one SHALL preserve the others. Copy and dismissal SHALL leave the source unchanged. Saved annotations SHALL queue feedback and satisfy comment content, and a saved annotation with a selected FYI dismiss SHALL queue Comment and dismiss. Typing an unsaved annotation SHALL leave the response queue unchanged. Notes required by an answer SHALL still be required.

#### Scenario: Deletion suggestion on a decision

- **WHEN** the human saves a deletion suggestion and submits without an answer
- **THEN** the original text persists, the decision remains open and the annotation appears in the accepted feedback

#### Scenario: Edit or remove during recovery

- **WHEN** the browser is reconciling an uncertain response that included an annotation
- **THEN** the annotation stays immutable until that exact payload has a definitive outcome

### Requirement: Card hand-off and shortcuts

The page SHALL offer a shortcut sheet and the reference board, tab and card keyboard navigation, including J and K for card movement, number keys for available response controls, and Enter to reopen a receipt. Editors SHALL receive ordinary text input. A completed queued decision answer, FYI dismissal, action completion or todo completion SHALL mark the chosen control, fold the card into an undoable receipt and hand off focus to the next unanswered card with a kind and position cue. A sticky progress control SHALL expose previous and next controls and status dots. Waiting cards SHALL be visually subdued and activatable. Comments and todo starts SHALL keep the item open. Repeated input and live re-rendering during a completion animation SHALL preserve the first response and focus hand-off. Reduced motion SHALL use opacity feedback without card movement.

#### Scenario: Navigate to a receipt

- **WHEN** the human uses K, the previous arrow or a progress dot to select a folded receipt
- **THEN** the receipt receives focus and can reopen with Enter

#### Scenario: Complete a card by touch

- **WHEN** a phone reader dismisses an FYI or marks an action or todo done
- **THEN** its receipt folds with Undo and the next unanswered card receives focus and its arrival cue

### Requirement: Phone review controls

At widths through 480 CSS pixels the page SHALL keep its footer outside the board scrollport. The footer SHALL show a full-width Submit (N) action alongside the overflow button when responses are queued. The overflow sheet SHALL contain the other applicable queue actions and the deferred toggle when available. With an empty queue the footer SHALL show Nothing queued and SHALL offer overflow while an applicable action remains, including Hide deferred after the last deferred item is restored. Opening the sheet SHALL move focus inside, and backdrop, Escape and selecting an action SHALL close it and restore focus when the overflow button is available. At 360 and 390 CSS pixels the four preset labels and two-digit counts SHALL fit without clipping or horizontal scrolling when viewing those presets. Zero visual badges SHALL be hidden on phone and their accessible counts retained.

#### Scenario: Show deferred with an empty queue

- **WHEN** the phone reader opens overflow with two deferred items on the selected board and nothing queued
- **THEN** Show deferred (2) reveals the items and closes the sheet, and Hide deferred reverses the filter

#### Scenario: Tap the last option

- **WHEN** the phone reader scrolls the last response control into view and taps it with the submit bar visible
- **THEN** the response queues and the fixed footer does not intercept the tap

### Requirement: Aurora and readable status

The page SHALL use the reference dark Aurora palette regardless of browser appearance preference, with frost-effect surfaces, pill tabs, a gradient heading and live remaining and queued counters. The focused card SHALL use the violet-to-cyan border, and reduced motion SHALL stop the ambient and border animations. Recommended options SHALL show the blue border, reason and Recommended pill. The Blocking pill SHALL use an opaque foreground with at least 4.5:1 contrast against its warning background at desktop and phone widths.

#### Scenario: View a blocking action

- **WHEN** a reader opens a blocking card in Aurora at phone or desktop width
- **THEN** the Blocking label meets the contrast threshold in the current appearance

### Requirement: Local owner review

Local setup SHALL grant its human reviewer access to the checkout's active board and its demo board. The CLI SHALL use the stored human credential for local Decide requests without explicit bearer credentials. The existing membership, board scope and ticket expiry SHALL apply.

#### Scenario: Review the project without manual credentials

- **WHEN** a local owner opens the project board after setup
- **THEN** the ticket can be exchanged for a human browser session without creating an administrator token or making a membership request.

### Requirement: Header totals

The header SHALL count queued responses across boards and tabs and show the number of selectable boards in the navigation rail.

#### Scenario: Two boards with a response on one

- **WHEN** two boards are selectable and the human queues one response on either board
- **THEN** the header changes from zero to one queued response and continues showing two boards

### Requirement: Open the confirmed domain from local review

The local Decide address setup completion FYI SHALL let an active local reviewer open the confirmed HTTPS address. The action SHALL issue a fresh, single-use ticket only after validating the local browser session, same-origin request, CSRF token and current HTTPS listener identity. The exchanged session SHALL use the same principal and board scope and SHALL expire no later than the source session. The ticket SHALL be redeemable only at the confirmed HTTPS origin. The FYI SHALL retain terminal recovery instructions.

#### Scenario: Continue review on the new address

- **WHEN** a reviewer opens the confirmed domain from the completion FYI while their local session is active
- **THEN** Decide opens there with the same board access and focuses the selected board.

#### Scenario: Reject unauthorized handoff

- **WHEN** the request lacks an active browser session, comes from another origin, lacks a valid CSRF token, or the HTTPS address fails to confirm the current listener
- **THEN** the service does not issue a link.

#### Scenario: Reject misuse of a handoff ticket

- **WHEN** a handoff ticket is exchanged on another origin, reused, or expired
- **THEN** the exchange does not create a browser session.

### Requirement: Integration review navigation

Decide SHALL traverse visible boards using parent board metadata, sibling sort order, and a stable board-ID tie-breaker. It SHALL show titles and exclude hidden boards. Boards with unresolved items SHALL remain reachable, including deferred work. A visible empty ancestor SHALL appear as a nonselectable header while it has a listed descendant. The selected board SHALL remain visible until navigation or lost authorization. Rail and tab counts SHALL reflect each local category and complete queued closures. An explicitly requested authorized board may be empty. A focused item SHALL select its owner and category.

When the embedding host configures task boards, boards whose external key is the host's configured task-board prefix followed by a positive integer without leading zeros SHALL appear in a flat Tasks group after the team boards, sorted by title with a board-ID tie-breaker. Board selection and drafts SHALL remain keyed by the Takk board ID if the owner changes its name or moves to the team rail. Without host task boards, Decide SHALL show no Tasks group and SHALL place every board in the team hierarchy.

#### Scenario: Board hierarchy through a trusted proxy

- **WHEN** a human exchanges a launch ticket on an allowed same-path proxy origin with visible nested boards, hidden boards, and a session return link
- **THEN** all requests stay on that origin, the rail follows the visible hierarchy and order, and the page exposes the session return link.

#### Scenario: Task-owned boards

- **WHEN** the host configures task boards and both team and task boards are available
- **THEN** the Tasks group follows the team hierarchy and uses each task board’s current title.

#### Scenario: No host task boards

- **WHEN** no task boards are configured and a board's external key looks like a task-board key
- **THEN** Decide shows no Tasks group and lists that board in the team hierarchy.

### Requirement: Read-only integration tasks

When the embedding host configures task boards, Decide SHALL show the host's task kind in a Tasks tab, with task state, blocker details, release readiness, PR link and evidence summary from the item and kind fields. Tasks SHALL have no response, annotation or defer controls. The tab SHALL keep finished items behind a Show finished control and render Done and Dropped outcomes with expandable notes. Task launch focus SHALL select the owning board and Tasks tab, enabling history and expanding the item when finished. Without host task boards, Decide SHALL show no Tasks tab.

#### Scenario: Inspect a task with a queued response

- **WHEN** the human focuses an active or finished Task with a response queued on another tab
- **THEN** task inspection and history leave the response intact and add no task response.

#### Scenario: Standalone tabs

- **WHEN** a human opens Decide on a board without host task boards
- **THEN** the tab strip shows Decisions, FYIs, Actions and Todos, and no Tasks tab.

### Requirement: Review interaction parity

Decide SHALL support implicit FYI comments and note-only action or todo feedback. Closing responses SHALL fold to receipts and advance focus with a progress cue in the current tab. The same numbered response controls SHALL work by keyboard, pointer and touch. Review queued SHALL show only queued responses, with written recovery available for closed or unavailable cards. Submit and Submit & close SHALL share revision checks and receipt-backed retries. At 600 CSS pixels or less the footer SHALL reserve its own space and expose secondary actions and deferred work through its overflow sheet. Standard tabs SHALL remain reachable at 360 CSS pixels without horizontal scrolling.

An already-closed response with an exact matching item and action SHALL settle a closing action when no written feedback remains to deliver. A note or annotation rejected because its item closed SHALL stay recoverable. A trigger-readiness update that keeps the authored revision SHALL preserve queued work.

#### Scenario: Phone response and deferred visibility

- **WHEN** a user queues a completion on a phone, follows the next-card hand-off, then clears the queue
- **THEN** the last response remains reachable above the footer and deferred work remains discoverable via overflow.

### Requirement: Relaunch browser review in place

The native launch command SHALL try to activate an existing Decide tab at the same origin and exact page path in supported macOS default browsers. It SHALL deliver the launch fragment to that document and fall back to the system opener when browser automation is unavailable, denied or slow. The page SHALL remove the new ticket fragment before exchange and preserve the same human’s drafts when applying the requested board and item.

#### Scenario: Launch a second board

- **WHEN** the new launch concerns the same origin and human as an existing review
- **THEN** the reused document applies the new focus and keeps the earlier draft.

### Requirement: Hidden parent during review

Decide SHALL omit boards that become hidden from the rail and its nested totals when it refreshes. A visible child that remains authorized SHALL remain reachable without the hidden parent's rail entry.

#### Scenario: Hide a parent of an authorized child

- **WHEN** a parent is hidden during a review session and its child remains visible and in scope
- **THEN** the parent disappears from the rail and no rollup for the parent includes the child's counts
- **AND** the reviewer can continue loading the child's items and counts

### Requirement: Remove and restore boards in Decide

A reviewer who can respond SHALL be able to remove the selected board from a "Board actions" (⋯) menu at the end of the row that holds the board's kind tabs, or at the end of the board heading row at phone widths where that row has no room. Remove board SHALL ask for inline confirmation that reads "Archive <name>? It leaves the rail. Its items and history are kept, and an agent posting to it brings it back." Confirming SHALL archive the board. Archived boards SHALL leave the rail, SHALL NOT count as empty, and SHALL be listed under an "Archived boards" disclosure at the bottom of the rail and the phone drawer, each with a Restore control that unarchives it. After archiving the selected board, Decide SHALL select another board. Remove board SHALL NOT be offered for a board with an external key unless the human session reports that host boards may be archived. Responses queued on an archived board SHALL be set aside, not counted or sent, and SHALL return when the board is restored. A review link that targets an archived board SHALL open another board, open the Archived boards list and say that the board is archived. Any reviewer who can read a board MAY restore it.

#### Scenario: Remove then restore a board

- **WHEN** the reviewer opens Board actions, chooses Remove board and confirms
- **THEN** the board leaves the rail and appears under Archived boards
- **AND** choosing Restore returns it to the rail in its normal place

#### Scenario: Cancel removal

- **WHEN** the reviewer chooses Remove board and then cancels
- **THEN** the board stays in the rail and nothing is archived

#### Scenario: Host board without opt-in

- **WHEN** the selected board has an external key and the host did not allow archiving host boards
- **THEN** Board actions does not offer Remove board

#### Scenario: Queued responses survive archiving

- **WHEN** the reviewer queues a response on a board and then archives it
- **THEN** the queued count drops and the board shows no dot
- **AND** restoring the board brings the queued response back

#### Scenario: Link to an archived board

- **WHEN** a review link names an archived board
- **THEN** Decide opens another board, opens Archived boards and says the board is archived and can be restored there

### Requirement: Honest rail attention dot

A board's rail dot SHALL show only when the reviewer has a response queued on an open item of that board or an open item needs another look. Drafts restored from browser storage SHALL be discarded when the board's item with the same ID was created at a different time than the stored item, so drafts from an earlier installation never attach to new items.

#### Scenario: Items created then closed

- **WHEN** items are posted to a board, the reviewer queues responses, and the items are then closed or read elsewhere
- **THEN** the board shows no dot and is folded as empty after Decide refreshes

#### Scenario: Draft from an earlier installation

- **WHEN** browser storage holds a queued draft for a board and item ID that the server now uses for a different item
- **THEN** Decide discards the draft, shows the item's real count and shows no dot

### Requirement: Board toolbar controls

The kind-tab pill bar SHALL float on the page background with no backdrop and no border line at rest. While it is stuck over scrolled content it SHALL show a solid backdrop spanning the whole cards column, with a faded lower edge and no border line, so that no card text shows through it. The row of kind tabs on a board SHALL show "Show deferred (N)" only when the board has at least one deferred item or deferred items are currently shown, so the reviewer can always hide them again. When no deferred item exists, the control SHALL be absent, and the Show deferred shortcut SHALL do nothing. The row SHALL end with the "Board actions" menu. When the board has finished items or history is shown, the menu SHALL start with "Show history", which becomes "Hide history" while history is shown, and SHALL NOT also appear as a separate toolbar button. The menu SHALL be drawn only when it has at least one item. Opening it SHALL move focus to its first item, Arrow keys, Home and End SHALL move between items, and Escape, Tab, an outside click or choosing an item SHALL close it, returning focus to the menu button after Escape or a choice. Choosing Remove board SHALL open the inline confirmation.

#### Scenario: Nothing deferred

- **WHEN** the selected board has no deferred item
- **THEN** the tab row shows no Show deferred control

#### Scenario: Deferred items appear

- **WHEN** the selected board has one deferred item
- **THEN** the tab row shows "Show deferred (1)", and after showing it the row shows "Hide deferred (1)" even once the item is restored

#### Scenario: History in the menu

- **WHEN** the reviewer opens Board actions on a board with finished items and chooses Show history
- **THEN** the menu closes, the board's history shows, and the menu now offers Hide history

At narrow widths, where the toolbar sits in the page flow instead of sticking, whatever follows the tab bar (cards, an empty state) SHALL start at or below the bar's bottom edge, at rest and when the page is scrolled.

#### Scenario: Narrow pane tab bar

- **WHEN** the page is 500 to 850 pixels wide
- **THEN** the first card and an empty state each start at or below the tab bar's bottom edge

#### Scenario: The pills float

- **WHEN** a reader views a board at rest, then scrolls it so the pill bar sticks
- **THEN** the bar has no background or border at rest, and while stuck a column-wide backdrop with a faded lower edge that hides the cards beneath

### Requirement: Narrow header menu

At widths through 720 CSS pixels, which includes the 481 to 600 pixel Claude desktop app browser pane, the header SHALL keep the product name and the board pager and SHALL fold the queued and board totals, the return link when one is configured, the settings link and the keyboard shortcuts button into one "Menu" button at the end of the header. Choosing the button SHALL open a panel that holds those controls with their usual labels and move focus into it. Escape, tabbing past either end, tapping outside or choosing an item SHALL close the panel, and Escape or closing the shortcuts dialog SHALL return focus to the button. Wider layouts SHALL keep every control in the header and show no menu button, and SHALL keep every queue control in the footer. At every width from 320 to 1440 CSS pixels the header SHALL fit on one line: the queued and board totals SHALL NOT wrap, the board pager text SHALL NOT be cut off, and nothing SHALL overlap or scroll the page sideways. The phone layout (Boards drawer, title-row board menu, two-row header) SHALL apply only through 480 CSS pixels. The sticky header SHALL NOT cover the board title. Resizing across the breakpoint SHALL move the controls without losing them.

#### Scenario: Open the phone header menu

- **WHEN** the reviewer on a 390 pixel wide screen chooses Menu
- **THEN** the totals, Settings, Keyboard shortcuts and, when configured, the return link are listed in a panel that fits the screen
- **AND** the board pager stays visible in the header

#### Scenario: Desktop pane header

- **WHEN** the window is 520 or 600 pixels wide and the board has two decisions
- **THEN** the header shows the product name, "Question 1 of 2" in full and the Menu button, and the totals are inside the menu
- **AND** nothing wraps, overlaps or scrolls sideways

#### Scenario: Wide header

- **WHEN** the window is wider than 720 pixels
- **THEN** the totals, return link, Settings and Keyboard shortcuts show in the header on one line and no Menu button shows

### Requirement: Submit shortcut

Command+Enter and Control+Enter SHALL submit the queued responses from anywhere on the Decide page, including while a card, a folded receipt, selectable text, an annotation or a text field has focus, and adding Shift SHALL use Submit & close, or Submit when the page is inside a frame. The focused control SHALL NOT also act on that key press, and plain Enter SHALL keep the behaviour of the focused control. The annotation comment editor SHALL keep the shortcut for saving its comment, and an open dialog SHALL keep it from submitting.

#### Scenario: Submit right after picking an option

- **WHEN** the human picks an option, focus is on a folded receipt and they press Command+Enter or Control+Enter
- **THEN** the queued answer is submitted and the receipt does not reopen

#### Scenario: Plain Enter on a receipt

- **WHEN** a folded receipt has focus and the human presses Enter without a modifier
- **THEN** the receipt reopens and nothing is submitted

### Requirement: One screen with scrolling columns

At every width and orientation Decide SHALL be exactly as tall as the viewport and the document SHALL NOT scroll. The header SHALL stay at the top edge and the queue controls bar at the bottom edge. In the wide layout the cards, the board sidebar and the annotation panel SHALL each scroll on their own; in the narrow layout the content between header and bar SHALL scroll as one. Scrolling to the end SHALL leave the last card ending at or above the bar's top edge. Safe-area insets SHALL be applied as padding inside the header and the bar, not on the page root. Scroll keys pressed with nothing focused SHALL scroll the cards.

#### Scenario: Wide touch device in landscape

- **WHEN** a touch device about 954 by 671 CSS pixels scrolls a long board to its end
- **THEN** the document's scroll position stays 0, the header is at the top, and the bar's bottom edge meets the viewport's bottom edge below the last card

#### Scenario: Scroll keys on desktop

- **WHEN** nothing is focused and the reader presses Page Down
- **THEN** the cards scroll and the header and bar stay in place

### Requirement: Same-origin framing

The Decide page SHALL allow pages of its own origin to frame it, with `frame-ancestors 'self'` in its content security policy, and SHALL refuse every other framer. It SHALL NOT send an `X-Frame-Options` header that contradicts this. Every other page and asset, including Settings, SHALL keep `frame-ancestors 'none'`.

Inside a frame the page cannot close a tab and cannot show a page that refuses framing, so it SHALL NOT offer Submit & close in its controls or shortcut list, and the Submit & close shortcut SHALL submit like Submit, leaving the board in place. The host return link SHALL open in the top window, the Settings link SHALL open in a new tab, and the page SHALL NOT offer to move the review to another address. Outside a frame these controls SHALL behave as before.

#### Scenario: A same-origin page frames Decide

- **WHEN** a page on the board's origin loads a review link in a frame
- **THEN** the board loads and answers can be submitted from the frame

#### Scenario: Another origin tries to frame Decide

- **WHEN** a page on a different origin frames Decide, or any page frames Settings
- **THEN** the browser refuses to display it

#### Scenario: Submit and close shortcut inside a frame

- **WHEN** the framed page has queued responses and the human presses Command+Shift+Enter or Control+Shift+Enter
- **THEN** the responses are submitted and the board stays usable, with no closing confirmation

#### Scenario: Links inside a frame

- **WHEN** the framed page shows a host return link and a Settings link
- **THEN** the return link navigates the top window and Settings opens in a new tab

### Requirement: Show what changed on an item

An unread item card with a pending, unredacted authored comparison SHALL show a Changed badge, the latest edit's note when present, and a comparison that identifies changed fields, added and removed body lines, and added, removed, reordered or edited decision options. Additions and removals SHALL be distinguishable using text as well as color. Reviewers with permission SHALL be able to mark the open item read at its current revision. The latest previous version SHALL remain available after acknowledgment and when the item is shown in closed history unless explicitly redacted. A card SHALL show a comparison only for an edit made after the human had seen the item, or after the human queued a draft response. Task rows in the task list SHALL NOT show the badge or comparison.

#### Scenario: Open an edited item in a fresh session

- **WHEN** the human opens a board containing an unread edited item
- **THEN** the card shows Changed and the note if supplied, and the human can see which content changed without having seen the old card in that browser

#### Scenario: Review edited options

- **WHEN** an edit changes an option's label or detail while keeping its ID, replaces another option, and changes the recommendation
- **THEN** the comparison identifies the edited, removed and added options and the recommendation change

#### Scenario: Acknowledge an edit

- **WHEN** the human marks the current revision read
- **THEN** the Changed badge and default comparison clear
- **AND** the previous version and latest comparison remain available on demand

#### Scenario: An item edited before anyone read it

- **WHEN** the human opens a card whose only edit happened before they had seen it
- **THEN** the card shows the current version without a Changed badge, note or comparison

### Requirement: Distinguish draft and submitted answers after edits

When a decision is edited after the human queues a choice, Decide SHALL preserve draft feedback and require review of the current revision before the choice can be submitted. If the decision is reopened after a submitted answer, the card SHALL show “Changed after you answered” and display the historical answer as stale without preselecting a current answer.

#### Scenario: A queued choice is edited before submission

- **WHEN** a decision changes after the human selects a choice, including across a browser reload
- **THEN** the card identifies that the draft needs review, shows the edit, and preserves the draft note and recoverable annotations
- **AND** the human must reconfirm the choice or replace it if it is gone before submitting

#### Scenario: A submitted decision returns to the queue

- **WHEN** an author reopens a decision on an active board through an eligible edit after submission
- **THEN** the decision reappears in the open queue with the changes and the previous answer marked stale
- **AND** acknowledging the edit does not confirm the old answer or dismiss its stale status

### Requirement: Explain a disabled Submit

When the queue's Submit button is disabled, its tooltip SHALL say why: responses are sending, the session expired, an answer is being written, the session cannot respond, nothing is queued, a queued item changed and needs review, or required notes are missing.

#### Scenario: Nothing is queued

- **WHEN** the human hovers the disabled Submit button with nothing queued
- **THEN** the tooltip says nothing is queued and to choose a response on a card

#### Scenario: A queued item changed

- **WHEN** a queued decision changes after the human chose a response
- **THEN** the disabled Submit tooltip says to review the changed item and reconfirm

### Requirement: Redact a previous version in Decide

Decide SHALL offer an authorized human a “Redact previous version” action on item cards with an existing comparison, including closed history and items whose comparison is normally hidden. The action SHALL identify the irreversible removal of the previous version and stored copies and require confirmation. A redacted comparison SHALL display “Previous version redacted” where the comparison would otherwise be shown. When Decide observes a redaction through the mutation response or a subsequent refresh, it SHALL discard cached and rendered redacted comparison content and disregard late responses for the discarded comparison. It SHALL remove source quotes and surrounding text from any active, stale or recovered draft annotations covered by the redaction, including persisted recovery data, and preserve separately typed notes or comments and existing draft review requirements.

#### Scenario: A human redacts from closed history

- **WHEN** an authorized human confirms redaction on a closed item with a previous version
- **THEN** the previous version is replaced by the redacted status and the card continues to show the current outcome

#### Scenario: A redaction overtakes an open comparison

- **WHEN** another session redacts a comparison currently displayed or loading in Decide
- **THEN** the invalidation refresh removes its text and shows the redacted status
- **AND** a late comparison response cannot restore the text after that refresh

#### Scenario: A browser resumes with a saved draft

- **WHEN** Decide restores a draft with annotations from a covered revision after refreshing item data
- **THEN** copied authored excerpts are absent from draft display, recovery and copy actions
- **AND** separately written notes and comments remain available

### Requirement: Attach images in the reply composer

Decide SHALL accept clipboard images pasted into the note field and image files dropped on it. The composer SHALL accept PNG, JPEG, WebP or GIF images without a per-reply count limit. It SHALL stage original bytes unchanged for supported images up to 25 MiB and within the 8192-pixel per-edge and 32-megapixel (32 × 1024 × 1024 pixels) canvas limits. It SHALL attempt resizing and re-encoding when an image exceeds either limit. Each image SHALL be staged in a separate PUT. It SHALL show a thumbnail and an accessible Remove control for each accepted image, and show a reason when an image is rejected. Text paste SHALL continue to work. Images SHALL count as content for open comments and FYI Comment and dismiss. Removing the last image SHALL clear an implicit comment if there is no remaining comment content. Required answer notes SHALL still require text.

#### Scenario: Paste a screenshot into an answer

- **WHEN** a reviewer chooses an answer and pastes a supported screenshot into its note field
- **THEN** Decide shows a removable thumbnail and includes the image when that answer is submitted

#### Scenario: Drop an image into an open comment

- **WHEN** a reviewer drops a valid image onto the note field without choosing an answer
- **THEN** the image alone can queue a comment where permitted and submitting it leaves the item open

#### Scenario: Preserve a full-size clipboard screenshot

- **WHEN** a reviewer pastes a 12 MiB PNG with a 5000-pixel long edge within the canvas limits
- **THEN** Decide stages the original bytes unchanged

#### Scenario: Shrink a large clipboard screenshot

- **WHEN** a reviewer pastes a PNG larger than 25 MiB into a reply with other images
- **THEN** Decide stages the resized image in a separate upload of at most 25 MiB and includes it with the other images on submission

### Requirement: Recover image drafts and preview them safely

Decide SHALL persist locally drafted images on a best-effort basis across reloads in the same browser and review scope. When browser image storage fails, Decide SHALL keep new draft images usable in memory for the current page and continue staged uploads independently of storage. Decide SHALL retain immutable pending attachment payloads across reloads in the same browser and review scope. A revision conflict SHALL preserve available images for explicit reconfirmation. If the item can no longer be answered, the reviewer SHALL be able to download the unsent local images. Decide SHALL use only same-origin protected image routes and local blob URLs for previews. Framed Decide SHALL use the same reply flow and SHALL preserve the draft and offer standalone Decide when its host proxy refuses the attachment request.

#### Scenario: Browser image storage fails

- **WHEN** browser storage cannot open the draft image database or persist a pasted image
- **THEN** Decide shows the image preview, stages the upload and includes the image when the reviewer submits the reply

#### Scenario: The connection drops after a reply is saved

- **WHEN** a reply with an image is saved but its browser response is lost, and the reviewer reloads and retries
- **THEN** the original receipt is recovered with one attachment and the reply is not queued again

#### Scenario: The proxy refuses a framed upload

- **WHEN** a reviewer submits an image from framed Decide and the host rejects the upload route or request size
- **THEN** the image stays in the draft, the failure is visible and Decide gives the reviewer a standalone route to retry

#### Scenario: The agent edits the item before submission

- **WHEN** an image draft is queued against a revision that is no longer current
- **THEN** the draft keeps its images and requires the reviewer to reconfirm against the current revision

### Requirement: Search items from the header

Decide SHALL show a 🔍 button with an accessible name in its header on every board view, including when the header folds into the menu. Activating it SHALL open a compact search box. Typing an item number or text SHALL search every board the session can read after a short pause. Each result SHALL show the item number, subject, board title and whether the item is open or resolved. Choosing a result SHALL show that item on its board, including resolved items and archived boards. Enter SHALL choose the first result, the arrow keys SHALL move between results and Esc SHALL close the box. The box SHALL fit narrow screens.

#### Scenario: Jump to an item on another board

- **WHEN** a reviewer opens search on one board, types an item number and presses Enter
- **THEN** Decide shows that item on its own board

#### Scenario: Close with Escape

- **WHEN** the search box is open and the reviewer presses Esc
- **THEN** the box closes and the page's other shortcuts work again

### Requirement: Inline Markdown links in item text

Decide SHALL render `[text](url)` as a single link displaying the label in formatted item text, including paragraphs, nested lists, bold text, option summaries, displayed receipt notes and opened historical items. The destination SHALL support query strings and balanced parentheses. Links SHALL use HTTP, HTTPS or mailto, open in a new tab and set `rel="noopener noreferrer"`. Labels and destinations SHALL be rendered safely without interpreting HTML. Links with unsupported destinations and links inside code spans SHALL display literally. Existing bare HTTP(S) links SHALL remain clickable.

#### Scenario: Review a linked entry in a nested bullet list

- **WHEN** a nested bullet contains `[App installs per location per month](https://sketch.thanx.com/frames/app-installs-per-location-per-month?tab=review&variant=main&v=1.0b), 1.0b`
- **THEN** Decide shows one link labeled “App installs per location per month” pointing to the full URL, followed by the text “, 1.0b”

#### Scenario: Follow a link in an option summary

- **WHEN** an option summary contains a bold Markdown link with balanced parentheses in its destination
- **THEN** Decide shows the bold label as a link and following it opens the destination without choosing the option

#### Scenario: Display a link with an unsupported destination

- **WHEN** a Markdown link specifies a destination scheme outside the allowed set
- **THEN** Decide displays the entire expression literally without creating a link

#### Scenario: Open a matching historical item

- **WHEN** a reviewer finds a resolved item by searching for text in its body and opens the result
- **THEN** Markdown links in the displayed body work the same way as in an open card

### Requirement: Preview host-served local files

Decide SHALL preserve absolute and home-relative path detection and literal copying. With no local file endpoint, it SHALL render recognized paths as plain text with Copy path. With an endpoint, the path link and View action SHALL open the same accessible modal.

#### Scenario: Standalone path rendering

- **WHEN** a local path appears without an endpoint configuration
- **THEN** it stays plain text with Copy path and no file URL.

#### Scenario: Allowed preview

- **WHEN** the host allows viewing the selected path
- **THEN** the file content comes first, under a single low-emphasis row holding the truncated file name, a zoom button for a zoomable image, a "File details" button shown as "..." and a compact close button.
- **AND** it displays images with fit and zoom, PDF inline, Markdown through the shared renderer with inert relative links, text in scrollable monospace with a wrapping toggle, and HTML in a frame with scripts and same-origin access sandboxed.

#### Scenario: File details menu

- **WHEN** a user activates "File details"
- **THEN** a menu shows the wrapping, selectable full path, size and type when known, Copy path, the raw link in a new tab, and Wrap lines for text.
- **AND** the button reports its expanded state and the menu is closed each time a file opens.
- **AND** activating the button again, pressing elsewhere in the modal including over an image or frame, or moving focus elsewhere closes it.
- **AND** Escape closes the menu and returns focus to the button, and a second Escape closes the modal.

#### Scenario: Preview unavailable

- **WHEN** a file is unsupported or too large to preview
- **THEN** the modal shows the name, size, an Open / download link and Copy path without opening the menu.
- **WHEN** access is denied or the file cannot be opened
- **THEN** the modal shows the reason and Copy path without opening the menu.

#### Scenario: Modal interaction

- **WHEN** a user views a file at desktop or phone width
- **THEN** the preview fits the viewport, touch targets are at least 44 CSS pixels and keyboard focus stays within the modal.
- **AND** Escape with the menu closed and backdrop click close it and focus returns to the opener.
- **AND** opening another path replaces the current preview.

### Requirement: Image zoom in file previews

An image preview SHALL open fitted whole. When the fitted image is narrower than the content area, the viewer SHALL offer zoom through the image itself and a keyboard-reachable control with an accessible name. Zoomed, the image SHALL be exactly as wide as the content area, keep its aspect ratio and need only vertical scrolling. The viewer SHALL recompute this when its size changes and SHALL leave browser pinch zoom available.

#### Scenario: Zoom a tall narrow image

- **WHEN** a user zooms a tall narrow image from the control
- **THEN** it fills the content width from its top with no sideways scrolling, and zooming out restores the whole-image fit.

#### Scenario: Zoom from a point on the image

- **WHEN** a user clicks a point on the fitted image
- **THEN** the zoomed view keeps that point in view.

#### Scenario: Image already fills the width

- **WHEN** the fitted image already spans the content width
- **THEN** no zoom control is offered and clicking the image does nothing.

### Requirement: Markdown blocks in item bodies and previews

The shared renderer SHALL render, in item bodies and Markdown file previews: pipe tables, fenced code blocks with backticks or tildes, four-space indented code, `#` and setext headings, nested block quotes, horizontal rules, `-`, `*`, `+` and numbered (`1.` or `1)`) lists with display-only task checkboxes, footnotes, and GitHub alert quotes (`[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`). A list item SHALL hold several paragraphs, nested lists of either type and other blocks indented under it. A block SHALL NOT need blank lines around it, except that indented code SHALL NOT interrupt a paragraph. Raw HTML other than the inert tags and embedded images SHALL NOT become live markup, and existing escaping and link scheme rules SHALL apply inside every block. Markdown file previews SHALL show leading front matter as a code block.

A table SHALL require a header row and a delimiter row with the same number of cells. It SHALL support column alignment, inline formatting in cells, optional outer pipes, `\|`, pipes inside inline code, short rows and long rows without losing text. A following line without a pipe SHALL NOT join the table. A wide table SHALL scroll inside its own container without scrolling the page or modal sideways.

#### Scenario: Table between lines of prose

- **WHEN** a body holds a table with prose directly before it and a local path line directly after it
- **THEN** the table has header cells, the prose stays outside it and the path keeps its Copy path and View actions.

#### Scenario: Oversized table

- **WHEN** many short rows follow a very wide header
- **THEN** no more than 1000 empty cells are added.

#### Scenario: Unusual link destination

- **WHEN** a link destination has a templated or malformed host
- **THEN** the page and the server both treat the whole expression as text.

#### Scenario: Pipes in ordinary text

- **WHEN** lines contain pipes without a valid delimiter row
- **THEN** they stay text.

#### Scenario: Annotate in and around a table

- **WHEN** a reviewer selects text in a table cell, or from the prose before it into it, and sends a comment or deletion suggestion
- **THEN** the server accepts the anchor and the table layout is unchanged by the highlight.

#### Scenario: Headings and code

- **WHEN** a body or file contains `## Part`, a line underlined with `===`, `#123 is an item` and a fenced block containing `# comment`
- **THEN** two headings appear without their markers, and `#123 is an item` and `# comment` stay literal.

#### Scenario: Blocks inside a list item

- **WHEN** a list item is followed by an indented second paragraph, a fenced block and a nested numbered list
- **THEN** all of them belong to that item.

#### Scenario: Alert and footnote

- **WHEN** a body holds a `> [!WARNING]` quote and a `[^1]` reference with its definition
- **THEN** a titled warning callout appears without the marker, and the reference shows a number matching a note at the end.

### Requirement: Local paths in inline code

With a local file endpoint, an inline code span whose whole content is one local path, as recognized in ordinary text, SHALL offer that path's link, View and Copy path controls inside the code span. A path containing spaces SHALL need the same quotes as in ordinary text. Any other code span, every fenced code block, and every code span when no endpoint is configured SHALL stay literal. The rendered text SHALL NOT change.

#### Scenario: Path in backticks

- **WHEN** a body contains a code span holding `~/.sketch/staging/x/report.html`, an absolute path or a quoted path with spaces
- **THEN** the path opens the file viewer and the code span's text is unchanged.

#### Scenario: Code that is more than a path

- **WHEN** a code span holds a command, two paths, a path with trailing punctuation or a web address
- **THEN** it stays literal.

#### Scenario: No endpoint

- **WHEN** no local file endpoint is configured
- **THEN** a code span holding a path stays literal.

### Requirement: One press closes the file viewer

One press on the file viewer's close button SHALL close the viewer, including while the "File details" menu is open, without the button moving first.

#### Scenario: Close a short preview with the menu open

- **WHEN** a user presses close on a short preview whose open menu has made the dialog taller
- **THEN** the viewer closes on that press.

### Requirement: Long bare links stay responsive

Trimming sentence punctuation and unbalanced closing brackets from a bare link SHALL take time proportional to its length. Balanced brackets SHALL stay in the link.

#### Scenario: Very long run of closing brackets

- **WHEN** a bare link is followed by hundreds of thousands of `)`
- **THEN** the body renders without stalling, the link ends before the run and no text is lost.

### Requirement: Inline Markdown formatting

Formatted item text and Markdown file previews SHALL render bold with `**` and strikethrough with `~~` around text on one line that contains none of that marker. They SHALL render italics with `*` or `_`, and strikethrough with a single `~`, only where the marker pair follows the start of the text, a space, an opening bracket or a dash; starts and ends with a letter or digit; holds no `*`, `_`, `~` or backtick; and is followed by the end of the text, a space, a closing bracket or sentence punctuation. The italic form SHALL also apply inside bold and strikethrough. Markers that meet neither form, including `__`, SHALL display as written.

Formatted text SHALL also render code spans delimited by equal runs of backticks, backslash escapes of ASCII punctuation, numeric and common named entities, and hard line breaks from two trailing spaces or a trailing backslash. A lone `_` or `*` inside an identifier, glob, path or address SHALL NOT become emphasis.

#### Scenario: Nested emphasis

- **WHEN** a body contains `**bold with _italic_ inside**` and `~once~`
- **THEN** each shows its formatting without markers.

#### Scenario: Code-like text

- **WHEN** a body contains `count(*)`, `__DEV__`, `snake_case_name`, `*.go and *.ts`, `src/**/*.ts`, `2*3*4` and `~/a and ~/b`
- **THEN** every character stays and nothing is italic, bold or struck.

#### Scenario: Marker inside bold

- **WHEN** a body contains `**Use count(*)** here`
- **THEN** it reads as written, as it did in 1.13.1.

### Requirement: Inert HTML tags

`<br>`, `<kbd>`, `<sub>`, `<sup>` and `<details>` with `<summary>`, written without attributes, SHALL render as elements created without any source attribute. Every other tag, and these tags with attributes or without a matching close, SHALL display as text. An opened details block SHALL stay open while the page refreshes.

#### Scenario: Tag with an attribute

- **WHEN** a body contains `<kbd onclick=x>a</kbd>` or `<img src=x>`
- **THEN** it displays literally and no element is created from it.

#### Scenario: Collapsed details

- **WHEN** a body holds a `<details>` block with a summary
- **THEN** it renders collapsed and opens on the summary without choosing an option.

### Requirement: Image syntax never loads remote content

`![alt](destination)` SHALL NOT create an image element. An HTTP or HTTPS destination SHALL show as a link labelled as an image. A local path SHALL show its label with a Copy path action and, with a local file endpoint, open the file viewer. Any other destination SHALL stay literal.

#### Scenario: Remote image

- **WHEN** a body contains `![chart](https://example.test/c.png)`
- **THEN** a link labelled as an image appears and no request is made until it is followed.

#### Scenario: Local image

- **WHEN** a body contains `![shot](/tmp/shot.png)` and an endpoint is configured
- **THEN** activating the labelled control previews the file.

### Requirement: Reference links and autolinks

Reference links (`[text][ref]`, `[ref][]`, `[ref]`), `<address>` autolinks, bare `www.` addresses and bare email addresses SHALL link under the same scheme rules as inline links. An inline or reference link MAY carry a quoted title. A definition SHALL be hidden only when its destination is allowed and something references it; otherwise its line SHALL stay visible.

#### Scenario: Reference link

- **WHEN** a body uses `[the report][r]` and defines `[r]: https://example.test/r`
- **THEN** one link labelled `the report` appears and the definition line is hidden.

#### Scenario: Line that only looks like a definition

- **WHEN** a body contains `[error]: timeout`
- **THEN** the line stays visible.

### Requirement: Formatted text keeps annotations and stays responsive

Rendered text, including all formatting above, SHALL match the server projection used for annotation anchors. Rendering long runs of delimiters or brackets and deeply nested input SHALL take time proportional to its length within fixed nesting limits.

#### Scenario: Annotate formatted text

- **WHEN** a reviewer selects across italics, a list item paragraph, a footnote reference or an alert and submits a comment
- **THEN** the server accepts the anchor.

#### Scenario: Hostile input

- **WHEN** a body holds a very long run of `*`, `_`, `[`, `>`, backticks or nested markers
- **THEN** it renders without stalling.

### Requirement: Send back control on actions

An open action SHALL offer Send back beside Done, with a number key, tooltip and keyboard help like other responses. Choosing it SHALL label the note box as the reason. Choosing it without a note, annotation or image SHALL focus the note box and show the inline error, and SHALL NOT allow submission. Actions that can be sent back SHALL accept text annotations. Typing a note without choosing a response SHALL still queue a comment.

A sent-back action SHALL show that it was sent back and not done, with the reason, without a blocking marker. It SHALL offer Done and a comment note. It SHALL NOT be offered as the next item to answer. It SHALL NOT count in board or tab totals, and its board SHALL NOT be hidden as empty. The controls SHALL work at desktop and phone widths.

#### Scenario: Send back without a reason

- **WHEN** a person presses Send back with an empty note
- **THEN** the note box has focus, an inline error shows and nothing can be submitted

#### Scenario: A sent-back card

- **WHEN** a person submits Send back with a reason
- **THEN** the card stays with its reason, the Actions count drops and no Blocking marker shows

### Requirement: Items left

The selected board's "items left" number, in both its text and its accessible label, SHALL count only items waiting on the reviewer: open items that are not deferred, not sent back, not of a quiet kind and not of the host's task kind. Todo is a quiet kind. A custom kind SHALL count unless its definition is quiet, and an item with no available definition SHALL count. An action waiting on a trigger (`trigger_pending`) SHALL NOT count, and SHALL count again once it is no longer pending. It SHALL stay listed and counted in the Actions tab and rail. When the number is zero while actions of the board are waiting, the page SHALL say beside it how many are waiting, as a control that opens the Actions tab at the first one, and an empty tab SHALL say they are waiting rather than that nothing is left. A queued response that closes or sends back an item SHALL remove it from the number, and showing deferred items SHALL NOT add them. The tab counts and rail columns SHALL keep counting every kind. The label SHALL read "item left" for exactly one and "items left" otherwise.

#### Scenario: A board with todos and tasks

- **WHEN** a board has 7 open decisions, 6 FYIs, 15 actions, 3 todos and 49 tasks
- **THEN** it says 28 items left
- **AND** the tabs show 7, 6, 15, 3 and 49

#### Scenario: Only todos and tasks remain

- **WHEN** a board's only open items are todos and tasks
- **THEN** it says 0 items left, the board stays in the rail and both tabs still list their items
- **AND** an empty tab says the board has nothing waiting on the reviewer

#### Scenario: Custom kinds

- **WHEN** a board has one open item of a normal custom kind and one of a quiet custom kind
- **THEN** it says 1 item left and the Other tab shows 2

#### Scenario: Deferred items are shown

- **WHEN** the reviewer shows deferred items
- **THEN** the number does not change

#### Scenario: An item arrives while the page is open

- **WHEN** an agent posts a todo and then a decision to the selected board
- **THEN** the number rises only for the decision

#### Scenario: A waiting action

- **WHEN** a board has one open decision and one action whose trigger is pending
- **THEN** it says 1 item left and the Actions tab still lists the action as waiting

#### Scenario: The trigger is met

- **WHEN** an agent clears the pending trigger while the page is open
- **THEN** the number rises by one

#### Scenario: Only waiting actions remain

- **WHEN** a board's only open items are two actions with pending triggers
- **THEN** it says 0 items left and 2 waiting
- **AND** choosing "2 waiting" opens the Actions tab

### Requirement: Blocking items call for attention

A blocker SHALL be an item counted in "items left" whose `blocking` field is true; a queued response that closes or sends back the item SHALL remove it. Decide SHALL update every blocker marker as items arrive, change and resolve, and SHALL show nothing at all, not a zero, where there are no blockers. Markers SHALL carry an icon and text or a number, not colour alone, SHALL be legible in every built-in theme, and SHALL NOT animate in a loop, play sound or raise a browser notification. "Items left" SHALL include blockers and not add them again.

Each board with blockers SHALL be marked in the desktop board list and the phone drawer with their number, distinct from the action count, with the accessible name "N blocking". The board list order SHALL NOT change. The selected board's header SHALL show "N blocking" next to "items left" as a button that opens the tab holding the first blocker, searching tabs in their order, and focuses that card. Each tab that holds a blocker SHALL be marked and SHALL say so in its accessible name. Where the board list is collapsed behind the board picker, the picker SHALL show the number of blockers on boards other than the selected one.

Blockers SHALL be shown ahead of other items in their tab, including ones that arrive or become blocking while the page is open, without moving the card being read on screen.

#### Scenario: A blocked board that is not selected

- **WHEN** one board has two blocking actions and another, with ordinary actions, is selected
- **THEN** only the first board's row is marked "2 blocking"
- **AND** on a phone the board picker says 2 blocking on other boards and the drawer marks that board

#### Scenario: Go to the first blocker

- **WHEN** the reviewer is on the Decisions tab of a board with blocking actions and presses "2 blocking"
- **THEN** the Actions tab opens with the first blocking action focused
- **AND** the blocking actions are listed ahead of the other actions

#### Scenario: A blocker arrives and is resolved

- **WHEN** an agent posts a blocking action while Decide is open, and later resolves it
- **THEN** the markers appear and then disappear without a reload
- **AND** the new card is listed ahead of the ordinary actions

#### Scenario: A queued response

- **WHEN** the reviewer queues Done or Send back for a blocking action
- **THEN** it leaves the blocker count at once

#### Scenario: Deferred and sent-back items

- **WHEN** a blocking action is deferred or sent back
- **THEN** it is not a blocker, even while deferred items are shown

#### Scenario: No blockers

- **WHEN** no board has a blocker
- **THEN** no marker, button or blocking text is present

#### Scenario: Custom kinds

- **WHEN** items of a normal and a quiet custom kind both have `blocking` true
- **THEN** only the normal one is a blocker

### Requirement: Submit keeps the reader's place
Submit SHALL NOT scroll to the top. The active card SHALL stay active, focused and at the same position on screen, even when answered cards above or below it disappear or other items arrive. A field being typed in SHALL keep its text, focus and caret. When the active card was itself submitted and closed, the next unanswered card after it, or else the nearest unanswered card before it, SHALL become active and focused and be brought into view with the smallest movement. When the list is too short to hold a position, the page SHALL use the closest possible one. Switching boards or tabs SHALL still start at the top.

#### Scenario: A skipped item with answered cards above it
- **WHEN** the reader skips an item, answers others above it and submits with that item active
- **THEN** it stays active and focused at the same position on screen

#### Scenario: The active card was submitted
- **WHEN** the active card closes with the submit
- **THEN** the next unanswered card, or else the nearest one before it, is active, focused and in view, and the board is not scrolled to the top

#### Scenario: Submit from Review queued
- **WHEN** the reader submits from the Queued responses page
- **THEN** the board shows the card they were on, at the place they left it

#### Scenario: A note being typed
- **WHEN** the reader submits with the keyboard while typing a note that is not queued
- **THEN** the note keeps its text, focus and caret, and its card keeps its position

#### Scenario: Partial failure
- **WHEN** some responses in a submit fail
- **THEN** the active card keeps its position and the page does not scroll to the failed items on its own

### Requirement: Submit result toast
The result of a Submit SHALL appear in a floating toast that takes no space in the page, so that showing or removing it moves nothing. The toast SHALL NOT cover the queue controls bar, its safe area or the active card's controls, SHALL NOT take focus, SHALL be announced politely to screen readers, SHALL be dismissible and SHALL NOT animate under reduced motion. A later Submit SHALL replace it. It SHALL also show when the submit empties the tab, beside the normal empty state.

A toast reporting success SHALL go away by itself after a few seconds, SHALL pause while hovered or focused, and SHALL disappear on navigation or further edits. A toast reporting a failed response or a failed board refresh SHALL NOT time out. While an item on a visible board, or a kept note, still needs another look it SHALL offer a control that goes to the first one, on whichever board and tab holds it, and it SHALL remain until dismissed, replaced, or nothing it reports still needs another look. The per-card status SHALL remain.

#### Scenario: Success
- **WHEN** every response is confirmed
- **THEN** the toast says "Answers sent", takes no focus, moves nothing and goes away after a few seconds

#### Scenario: Hovered or focused
- **WHEN** the pointer or focus is on a success toast
- **THEN** it stays until both have left

#### Scenario: Failure
- **WHEN** a response needs another look
- **THEN** the toast says how many were sent and how many were not, does not time out, and its control focuses the first such item

#### Scenario: The last item
- **WHEN** a submit empties the tab
- **THEN** the empty state and the toast both show

### Requirement: A chosen response stays chosen
Pressing a response button by click, double click, repeated click, tap or key SHALL leave that response chosen. It SHALL NOT clear it or change it to a different response, including on a card reopened from its folded line. The one exception is that Dismiss on an FYI with a note, annotation or image means Comment and dismiss. Only Clear queued response, Undo, the X key or choosing another response SHALL remove or replace a chosen response. An open card with a queued response SHALL offer Clear queued response beside the description of what will be sent. A note, annotation or image added before or after choosing Done SHALL be submitted as Done with that content in one response.

#### Scenario: Done pressed again
- **WHEN** a person writes a note, chooses Done, reopens the card and presses Done or the 1 key again
- **THEN** Done stays chosen and Submit sends one done response carrying the note

#### Scenario: A note added after Done
- **WHEN** a person chooses Done and then writes a note or attaches an image
- **THEN** Submit sends done with that content, the action closes and its card leaves

#### Scenario: The item changed before the response arrived
- **WHEN** Submit is refused because the item changed
- **THEN** the chosen response stays, and is sent only after the person reconfirms it

#### Scenario: Undo
- **WHEN** a person presses Clear queued response on a card with Done chosen
- **THEN** nothing is queued for that item

### Requirement: Say what will be sent
An open card with a queued response, its folded line and the Queued responses page SHALL describe in words what Submit will send: the response, the note, the number of images and annotations, and that the item stays open when it does. A note without a chosen response SHALL read "Comment only · stays open". Text that will not be sent with the response SHALL be named as not sent. A folded line for a response that leaves the item open SHALL carry a neutral comment mark instead of the check mark.

#### Scenario: Done with a note
- **WHEN** a person has a note and Done chosen
- **THEN** the card says "Done, with your note"

#### Scenario: Comment only
- **WHEN** a person has only typed a note on an action
- **THEN** the card says "Comment only · stays open"

### Requirement: Show sent comments
An open item's card SHALL show the comments the person has sent on it, each headed "You commented", with the text, annotations and images. It SHALL still show them after a reload. A long comment SHALL stay readable without filling the page. Content removed by redaction SHALL NOT be shown again.

#### Scenario: A comment leaves the item open
- **WHEN** a person submits a note alone on an action and reloads the page
- **THEN** the card shows "You commented" with the note

#### Scenario: A redacted version
- **WHEN** a comment quoted or pictured a version that is later redacted
- **THEN** the card keeps the person's own text and shows neither the quote nor the image

### Requirement: Send back control on todos

An open todo that is not started SHALL offer Send back beside Done, Dropped and Start it, and SHALL behave as Send back does on an action: a number key, tooltip and keyboard help, a note box labelled as the reason, a required reason, text annotations and a sent-back card with the reason. The sent-back card SHALL offer Done, Dropped, Start it and a comment note, and no Defer. It SHALL NOT be offered as the next item to answer or counted in board or tab totals, and its board SHALL NOT be hidden as empty. The controls SHALL work at desktop and phone widths.

#### Scenario: Send back without a reason

- **WHEN** a person presses Send back on a todo with an empty note
- **THEN** the note box has focus, an inline error shows and nothing can be submitted

#### Scenario: A sent-back todo card

- **WHEN** a person submits Send back with a reason
- **THEN** the card stays with its reason, the Todos count drops and it can still be started, done or dropped

#### Scenario: A started todo

- **WHEN** a todo is started
- **THEN** it offers no Send back

