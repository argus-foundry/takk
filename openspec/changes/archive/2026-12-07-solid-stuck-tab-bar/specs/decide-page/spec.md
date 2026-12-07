## MODIFIED Requirements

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

At narrow widths, where the toolbar sits in the page flow instead of sticking, whatever follows the tab bar (cards, the sent confirmation, an empty state) SHALL start at or below the bar's bottom edge, at rest and when the page is scrolled.

#### Scenario: Narrow pane tab bar

- **WHEN** the page is 500 to 850 pixels wide
- **THEN** the first card, the sent confirmation and an empty state each start at or below the tab bar's bottom edge

#### Scenario: The pills float

- **WHEN** a reader views a board at rest, then scrolls it so the pill bar sticks
- **THEN** the bar has no background or border at rest, and while stuck a column-wide backdrop with a faded lower edge that hides the cards beneath
