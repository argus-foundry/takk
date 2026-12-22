## ADDED Requirements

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
