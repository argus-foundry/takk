## ADDED Requirements

### Requirement: Claude Code band open count

The "open" number in the Claude Code plugin's band and pane SHALL count only open items waiting on the person: it SHALL leave out deferred and sent-back items, todos, and items of custom kinds the board defines as quiet.

#### Scenario: A board with todos and a quiet custom kind

- **WHEN** a board has two open decisions, three todos and one item of a quiet custom kind
- **THEN** the band says 2 open

#### Scenario: Only todos remain

- **WHEN** a board's only open items are todos
- **THEN** the band says 0 open
