## MODIFIED Requirements

### Requirement: Board rail and tabs

The page SHALL present a desktop board rail and one selected board, and expose the same authorized board navigation in a phone drawer. The rail SHALL show aligned, accessible decision, FYI, action and todo counts and board-local attention indicators. Boards with unresolved items, including deferred items, and the selected board SHALL be visible. When supplied, generic parent and sort metadata SHALL preserve the source rail order and nesting, with empty ancestors appearing as headings. The page SHALL honor an authorized board and item focus, default to the first board with non-deferred open items, then fall back to one with deferred items. A focused item SHALL open its tab and receive a visible focus cue. Empty boards SHALL have an empty state. A separate whole-page empty state SHALL be shown when there is no board to select. Preset tabs SHALL remain available at zero counts. When custom items exist, their controls SHALL remain reachable. Switching boards or tabs SHALL preserve drafts and queue state. Decisions SHALL appear in ID order, with blocking actions ahead of other actions.

An empty board is a board that is not archived and has no open items, counting deferred items as open. Empty boards other than the selected board SHALL be hidden by default. When any are hidden, the bottom of the rail and of the phone drawer SHALL show a quiet "Show empty boards" switch, not a board-shaped row, that carries the number of hidden boards and, when turned on, reveals them in place in their normal order and nesting. Turning it off hides them again. The switch SHALL be a keyboard-operable control that exposes its on or off state to assistive technology, and the Archived boards disclosure SHALL sit directly above it. The expanded or collapsed state SHALL be remembered for the browser across boards and reloads, and the page SHALL default to collapsed when storage is unavailable. An ancestor heading SHALL stay visible when any descendant is visible, and N SHALL count only boards that are actually hidden, not empty ancestors shown as headings. A board SHALL stop counting as empty, and reappear, as soon as it has an open item.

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

## ADDED Requirements

### Requirement: Board toolbar controls

The row of kind tabs on a board SHALL show "Show deferred (N)" only when the board has at least one deferred item or deferred items are currently shown, so the reviewer can always hide them again. When no deferred item exists, the control SHALL be absent, and the Show deferred shortcut SHALL do nothing. The row SHALL end with the "Board actions" menu. When the board has finished items or history is shown, the menu SHALL start with "Show history", which becomes "Hide history" while history is shown, and SHALL NOT also appear as a separate toolbar button. The menu SHALL be drawn only when it has at least one item. Opening it SHALL move focus to its first item, Arrow keys, Home and End SHALL move between items, and Escape, Tab, an outside click or choosing an item SHALL close it, returning focus to the menu button after Escape or a choice. Choosing Remove board SHALL open the inline confirmation.

#### Scenario: Nothing deferred

- **WHEN** the selected board has no deferred item
- **THEN** the tab row shows no Show deferred control

#### Scenario: Deferred items appear

- **WHEN** the selected board has one deferred item
- **THEN** the tab row shows "Show deferred (1)", and after showing it the row shows "Hide deferred (1)" even once the item is restored

#### Scenario: History in the menu

- **WHEN** the reviewer opens Board actions on a board with finished items and chooses Show history
- **THEN** the menu closes, the board's history shows, and the menu now offers Hide history

### Requirement: Narrow header menu

At widths through 600 CSS pixels the header SHALL keep the product name and the board pager and SHALL fold the queued and board totals, the return link when one is configured, the settings link and the keyboard shortcuts button into one "Menu" button at the end of the header. Choosing the button SHALL open a panel that holds those controls with their usual labels and move focus into it. Escape, tabbing past either end, tapping outside or choosing an item SHALL close the panel, and Escape or closing the shortcuts dialog SHALL return focus to the button. Wider layouts SHALL keep every control in the header and show no menu button. Resizing across the breakpoint SHALL move the controls without losing them.

#### Scenario: Open the phone header menu

- **WHEN** the reviewer on a 390 pixel wide screen chooses Menu
- **THEN** the totals, Settings, Keyboard shortcuts and, when configured, the return link are listed in a panel that fits the screen
- **AND** the board pager stays visible in the header

#### Scenario: Wide header

- **WHEN** the window is wider than 600 pixels
- **THEN** the totals, return link, Settings and Keyboard shortcuts show in the header and no Menu button shows
