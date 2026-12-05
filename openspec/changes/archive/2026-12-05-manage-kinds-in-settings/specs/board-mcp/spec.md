## ADDED Requirements

### Requirement: Kind guidance in server instructions

The MCP server SHALL return instructions when a client initializes. The instructions SHALL contain the core board-usage rules followed by every kind in the effective default list, each with its label, key and current guidance. They SHALL state that they were fixed when the session started and tell the agent to call `board_kinds` if unsure because the list may have changed. The stdio transport SHALL return the daemon's instructions when a credential already exists, or the core rules alone when no credential exists or the daemon is not reachable. Initializing a stdio session SHALL NOT register a project credential. Instructions SHALL use the generic board vocabulary. The bundled board-usage skill SHALL defer to the instructions and `board_kinds` and present the built-in kinds only as examples.

#### Scenario: A new session sees edited guidance

- **WHEN** the owner edits a kind's guidance in Settings and an agent then starts a new MCP session
- **THEN** the initialize result's instructions contain the edited guidance

#### Scenario: A turned-off kind leaves the instructions

- **WHEN** the owner turns a kind off and an agent then starts a new MCP session
- **THEN** the instructions do not list that kind

#### Scenario: The daemon is not running

- **WHEN** a stdio client initializes while the daemon is unreachable or before the project has a credential
- **THEN** initialization succeeds with the core rules and the instruction to call `board_kinds`
- **AND** no project credential is registered until the first tool call
