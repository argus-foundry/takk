## MODIFIED Requirements

### Requirement: Claude Code band open count

The "open" number in the Claude Code plugin's band and pane SHALL count only open items waiting on the person: it SHALL leave out deferred and sent-back items, todos, actions waiting on a trigger, and items of custom kinds the board defines as quiet. When that number is zero while actions are waiting on a trigger, the band and pane SHALL also say how many are waiting and SHALL NOT say only that nothing is open.

#### Scenario: A board with todos and a quiet custom kind

- **WHEN** a board has two open decisions, three todos and one item of a quiet custom kind
- **THEN** the band says 2 open

#### Scenario: Only todos remain

- **WHEN** a board's only open items are todos
- **THEN** the band says 0 open

#### Scenario: Only waiting actions remain

- **WHEN** a board's only open items are two actions with pending triggers
- **THEN** the band says 0 ready and 2 waiting
