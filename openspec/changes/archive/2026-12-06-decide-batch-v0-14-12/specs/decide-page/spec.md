## MODIFIED Requirements

### Requirement: Phone review controls

At widths through 480 CSS pixels the page SHALL keep its footer outside the board scrollport. The footer SHALL show a full-width Submit (N) action alongside the overflow button when responses are queued. The overflow sheet SHALL contain the other applicable queue actions and the deferred toggle when available. With an empty queue the footer SHALL show Nothing queued and SHALL offer overflow while an applicable action remains, including Hide deferred after the last deferred item is restored. Opening the sheet SHALL move focus inside, and backdrop, Escape and selecting an action SHALL close it and restore focus when the overflow button is available. At 360 and 390 CSS pixels the four preset labels and two-digit counts SHALL fit without clipping or horizontal scrolling when viewing those presets. Zero visual badges SHALL be hidden on phone and their accessible counts retained.

#### Scenario: Show deferred with an empty queue

- **WHEN** the phone reader opens overflow with two deferred items on the selected board and nothing queued
- **THEN** Show deferred (2) reveals the items and closes the sheet, and Hide deferred reverses the filter

#### Scenario: Tap the last option

- **WHEN** the phone reader scrolls the last response control into view and taps it with the submit bar visible
- **THEN** the response queues and the fixed footer does not intercept the tap

### Requirement: Narrow header menu

At widths through 480 CSS pixels the header SHALL keep the product name and the board pager and SHALL fold the queued and board totals, the return link when one is configured, the settings link and the keyboard shortcuts button into one "Menu" button at the end of the header. Choosing the button SHALL open a panel that holds those controls with their usual labels and move focus into it. Escape, tabbing past either end, tapping outside or choosing an item SHALL close the panel, and Escape or closing the shortcuts dialog SHALL return focus to the button. Wider layouts, including pane widths of 600 to 900 pixels, SHALL keep every control in the header (wrapping rather than overlapping or clipping) and show no menu button, and SHALL keep every queue control in the footer. The sticky header SHALL NOT cover the board title. Resizing across the breakpoint SHALL move the controls without losing them.

#### Scenario: Open the phone header menu

- **WHEN** the reviewer on a 390 pixel wide screen chooses Menu
- **THEN** the totals, Settings, Keyboard shortcuts and, when configured, the return link are listed in a panel that fits the screen
- **AND** the board pager stays visible in the header

#### Scenario: Wide header

- **WHEN** the window is wider than 480 pixels
- **THEN** the totals, return link, Settings and Keyboard shortcuts show in the header and no Menu button shows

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

