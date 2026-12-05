## ADDED Requirements

### Requirement: Board archive

The service SHALL let a human principal with the respond grant, including a Decide browser session, or an administrator archive a board it can access. Agents and integrations SHALL be refused. A board with an external key SHALL be refused unless the embedding host allowed archiving host boards. Archiving SHALL keep the board's items, responses, history, members and settings, and every credential that could read, post to, answer or acknowledge on the board SHALL keep that access. Board reads and listings SHALL include archived boards with `archived: true` and the archive time. Archiving an archived board SHALL succeed without change.

A human, administrator, agent or integration that can access a board SHALL be able to unarchive it. Posting a new item to an archived board SHALL unarchive it in the same transaction. Each archive and each unarchive that changes the board SHALL record a board event with the operation, time, principal and reason.

#### Scenario: Owner archives a board

- **WHEN** a human reviewer archives a board with open items
- **THEN** the board lists as archived and its items remain readable and answerable
- **AND** a board event records the archive

#### Scenario: Agent cannot archive

- **WHEN** an agent or integration asks to archive a board
- **THEN** the service refuses it as forbidden and the board stays active

#### Scenario: Post unarchives

- **WHEN** an agent posts an item to an archived board
- **THEN** the post succeeds, the board is no longer archived and a board event records the unarchive

#### Scenario: Host board guard

- **WHEN** a human asks to archive a board that has an external key
- **THEN** the service refuses it unless the host allowed archiving host boards
