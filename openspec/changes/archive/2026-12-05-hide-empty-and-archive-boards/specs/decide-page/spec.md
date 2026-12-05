## MODIFIED Requirements

### Requirement: Board rail and tabs

The page SHALL present a desktop board rail and one selected board, and expose the same authorized board navigation in a phone drawer. The rail SHALL show aligned, accessible decision, FYI, action and todo counts and board-local attention indicators. Boards with unresolved items, including deferred items, and the selected board SHALL be visible. When supplied, generic parent and sort metadata SHALL preserve the source rail order and nesting, with empty ancestors appearing as headings. The page SHALL honor an authorized board and item focus, default to the first board with non-deferred open items, then fall back to one with deferred items. A focused item SHALL open its tab and receive a visible focus cue. Empty boards SHALL have an empty state. A separate whole-page empty state SHALL be shown when there is no board to select. Preset tabs SHALL remain available at zero counts. When custom items exist, their controls SHALL remain reachable. Switching boards or tabs SHALL preserve drafts and queue state. Decisions SHALL appear in ID order, with blocking actions ahead of other actions.

An empty board is a board that is not archived and has no open items, counting deferred items as open. Empty boards other than the selected board SHALL be hidden by default. When any are hidden, the bottom of the rail and of the phone drawer SHALL show a "Show N empty boards" control that reveals them in place in their normal order and nesting, and then offers to hide them again. The expanded or collapsed state SHALL be remembered for the browser across boards and reloads, and the page SHALL default to collapsed when storage is unavailable. An ancestor heading SHALL stay visible when any descendant is visible, and N SHALL count only boards that are actually hidden, not empty ancestors shown as headings. A board SHALL stop counting as empty, and reappear, as soon as it has an open item.

#### Scenario: Selected board becomes empty

- **WHEN** the selected board loses its last unresolved item
- **THEN** the board stays selected and visible in the rail with zero counts

#### Scenario: Focus an FYI

- **WHEN** a launch identifies an authorized open FYI
- **THEN** its board and FYIs tab are selected and the item is highlighted

#### Scenario: Empty boards are folded

- **WHEN** the reviewer can see one board with an open item and two boards without open or deferred items
- **THEN** the rail lists the board with the item and shows "Show 2 empty boards"
- **AND** choosing the control shows both boards in place with zero counts and offers "Hide empty boards"
- **AND** after a reload the rail stays expanded

#### Scenario: A post brings an empty board back

- **WHEN** an agent posts to a hidden empty board while Decide is open
- **THEN** the board appears in the rail with its count and the control's number drops by one

## ADDED Requirements

### Requirement: Remove and restore boards in Decide

A reviewer who can respond SHALL be able to remove the selected board from a "Board actions" menu beside the board heading. Remove board SHALL ask for inline confirmation that reads "Archive <name>? It leaves the rail. Its items and history are kept, and an agent posting to it brings it back." Confirming SHALL archive the board. Archived boards SHALL leave the rail, SHALL NOT count as empty, and SHALL be listed under an "Archived boards" disclosure at the bottom of the rail and the phone drawer, each with a Restore control that unarchives it. After archiving the selected board, Decide SHALL select another board. Remove board SHALL NOT be offered for a board with an external key unless the human session reports that host boards may be archived. Responses queued on an archived board SHALL be set aside, not counted or sent, and SHALL return when the board is restored. A review link that targets an archived board SHALL open another board, open the Archived boards list and say that the board is archived. Any reviewer who can read a board MAY restore it.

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
