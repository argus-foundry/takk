## ADDED Requirements

### Requirement: Board archive routes

REST SHALL expose `POST /api/v1/boards/{board}/archive` and `POST /api/v1/boards/{board}/unarchive`, which return the board. The archive route SHALL accept a Decide browser session with its CSRF token. Board resources SHALL include `archived` and, when archived, `archived_at`. Board lists SHALL include archived boards.

#### Scenario: Archive and unarchive through REST

- **WHEN** a human archives a board and an agent then unarchives it through REST
- **THEN** the responses show `archived: true` and then `archived: false`
- **AND** the agent's board list includes the board throughout
