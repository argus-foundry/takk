## MODIFIED Requirements

### Requirement: Board rail and tabs

The page SHALL present a desktop board rail and one selected board, and expose the same authorized board navigation in a phone drawer. The rail SHALL show aligned, accessible decision, FYI, action and todo counts and board-local attention indicators. Boards with unresolved items, including deferred items, and the selected board SHALL be visible. When supplied, generic parent and sort metadata SHALL preserve the source rail order and nesting, with empty ancestors appearing as headings. The page SHALL honor an authorized board and item focus, default to the first board with non-deferred open items, then fall back to one with deferred items. A focused item SHALL open its tab and receive a visible focus cue. Empty boards SHALL have an empty state. A separate whole-page empty state SHALL be shown when there is no board to select. Preset tabs SHALL remain available at zero counts. When custom items exist, their controls SHALL remain reachable. Switching boards or tabs SHALL preserve drafts and queue state. Decisions SHALL appear in ID order, with blocking actions ahead of other actions.

An empty board is a board that is not archived and has no open items, counting deferred items as open. Empty boards other than the selected board SHALL be hidden by default. When any are hidden, the bottom of the rail, pinned to its lower edge even when the board list is short, and of the phone drawer SHALL show a quiet "Show empty boards" switch, not a board-shaped row, that carries the number of hidden boards and, when turned on, reveals them in place in their normal order and nesting. Turning it off hides them again. The switch SHALL be a keyboard-operable control that exposes its on or off state to assistive technology, and the Archived boards disclosure SHALL sit directly above it. The expanded or collapsed state SHALL be remembered for the browser across boards and reloads, and the page SHALL default to collapsed when storage is unavailable. An ancestor heading SHALL stay visible when any descendant is visible, and N SHALL count only boards that are actually hidden, not empty ancestors shown as headings. A board SHALL stop counting as empty, and reappear, as soon as it has an open item.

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

### Requirement: Queue controls and confirmation

The page SHALL expose Review queued, Copy responses, Submit and Submit & close when applicable. The Queued responses page SHALL start with a short plain description: answers chosen but not sent yet, agents see them when the person presses Submit, and each can be changed on its board or cleared to leave the item open. Review queued SHALL show only queued responses, grouped by board, with one status line per item and controls to revisit or remove queued responses. All required notes across boards and tabs SHALL be valid before submission. Submit SHALL stay on the selected board and tab, refresh counts and show a compact confirmation when open cards remain. The confirmation SHALL disappear on navigation or further edits. Queue counts SHALL subtract only valid pending closures from the visible open snapshot.

#### Scenario: Required note in another tab

- **WHEN** an answer needs a note and the human switches tabs before supplying it
- **THEN** the answer remains in review and both Submit controls stay disabled until corrected or cleared

#### Scenario: The queued page explains itself

- **WHEN** the person opens Review queued
- **THEN** a short description under the Queued responses heading says the answers are not sent until Submit
