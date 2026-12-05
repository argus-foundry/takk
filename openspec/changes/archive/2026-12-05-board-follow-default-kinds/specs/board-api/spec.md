## ADDED Requirements

### Requirement: Board kinds follow-default setting

`GET /api/boards/{board}/settings` SHALL return `kinds`, the board's configured list including turned-off kinds, and `follows_default`, true when the board has no list of its own. `PATCH /api/boards/{board}/settings` SHALL accept exactly one of `{"kinds": [...]}`, which gives the board its own list, or `{"follows_default": true}`, which removes it. The response SHALL return the kinds the board now offers and `follows_default`. A body that sends neither, sends `kinds` as null, sends both, or sends `follows_default` false without a list SHALL be rejected as invalid input and leave the board unchanged.

#### Scenario: A board is reset

- **WHEN** an administrator patches a board with its own list using `{"follows_default": true}`
- **THEN** the response has `follows_default` true and lists the default kinds that are on
- **AND** a following GET returns `follows_default` true

#### Scenario: An ambiguous write is refused

- **WHEN** a client patches with `{}`, `{"kinds": null}` or both fields
- **THEN** the response is 400 and the board keeps its list
