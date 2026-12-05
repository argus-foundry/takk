## ADDED Requirements

### Requirement: Unarchive board tool

The MCP server SHALL provide `board_unarchive` with argument `board_id`, using the same service operation as REST, and return the board. `board_list_boards` SHALL include archived boards marked `archived: true`. No MCP tool SHALL archive a board.

#### Scenario: Agent restores an archived board

- **WHEN** an agent lists boards, finds one marked archived and calls `board_unarchive`
- **THEN** the board is returned with `archived: false` and Decide shows it again
