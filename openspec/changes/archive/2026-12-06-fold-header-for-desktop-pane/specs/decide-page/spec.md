## MODIFIED Requirements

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
