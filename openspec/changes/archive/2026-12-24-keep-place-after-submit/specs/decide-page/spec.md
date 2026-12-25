## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Queue controls and confirmation
The page SHALL expose Review queued, Copy responses, Submit and Submit & close when applicable. The Queued responses page SHALL start with a short plain description: answers chosen but not sent yet, agents see them when the person presses Submit, and each can be changed on its board or cleared to leave the item open. Review queued SHALL show only queued responses, grouped by board, with one status line per item and controls to revisit or remove queued responses. All required notes across boards and tabs SHALL be valid before submission. Submit SHALL stay on the selected board and tab, refresh counts and show the result in the submit result toast. Queue counts SHALL subtract only valid pending closures from the visible open snapshot.

#### Scenario: Required note in another tab

- **WHEN** an answer needs a note and the human switches tabs before supplying it
- **THEN** the answer remains in review and both Submit controls stay disabled until corrected or cleared

#### Scenario: The queued page explains itself

- **WHEN** the person opens Review queued
- **THEN** a short description under the Queued responses heading says the answers are not sent until Submit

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

