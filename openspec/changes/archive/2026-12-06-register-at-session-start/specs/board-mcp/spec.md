## MODIFIED Requirements

### Requirement: Automatic local project credential

For a working directory without an explicit or project credential, the stdio proxy SHALL register, as the session starts rather than at the first tool call, and reuse the default project agent in the verified loopback daemon's local database. It SHALL store the credential in a mode 0600 file under the user data directory. The project identifier SHALL use the same directory naming convention as `init` when possible and a stable directory-specific identifier for unusable basenames. Registration at start SHALL be fail-soft: while the daemon is not reachable the proxy SHALL retry about once a second for two minutes, any other failure SHALL end the attempt without failing the session, and the first tool call SHALL register as before. Every project directory where a session starts therefore gets a credential. If a registered quickstart reviewer is available, the new project's active board SHALL use the existing local review membership rules.

#### Scenario: An uninitialized project can post

- **WHEN** Quickstart has been run and a stdio client starts in an uninitialized project with no environment credential
- **THEN** Its post succeeds on the working directory's project board
- **AND** The project credential is stored privately outside the working directory

#### Scenario: An initialized session keeps its scope

- **WHEN** A client starts with an existing default project token or a named session credential
- **THEN** It uses that credential and its existing project and inbox

#### Scenario: Registration at session start

- **WHEN** a stdio client starts in a project with no credential while the daemon is running
- **THEN** the project credential is registered and stored before any tool call, and the plugin band shows the board within about a second


### Requirement: Kind guidance in server instructions

The MCP server SHALL return instructions when a client initializes. The instructions SHALL contain the core board-usage rules followed by every kind in the effective default list, each with its label, key and current guidance. They SHALL state that they were fixed when the session started and tell the agent to call `board_kinds` if unsure because the list may have changed. The stdio transport SHALL return the daemon's instructions when a credential already exists, or the core rules alone when no credential exists or the daemon is not reachable. Initializing a stdio session SHALL register the project credential when the daemon is reachable, so the instructions come from the daemon; when it cannot, the core rules alone are returned. Instructions SHALL use the generic board vocabulary. The bundled board-usage skill SHALL defer to the instructions and `board_kinds` and present the built-in kinds only as examples.

#### Scenario: A new session sees edited guidance

- **WHEN** the owner edits a kind's guidance in Settings and an agent then starts a new MCP session
- **THEN** the initialize result's instructions contain the edited guidance

#### Scenario: A turned-off kind leaves the instructions

- **WHEN** the owner turns a kind off and an agent then starts a new MCP session
- **THEN** the instructions do not list that kind

#### Scenario: The daemon is not running

- **WHEN** a stdio client initializes while the daemon is unreachable or before the project has a credential
- **THEN** initialization succeeds with the core rules and the instruction to call `board_kinds`
- **AND** no credential is registered while the daemon is unreachable, and registration is retried in the background and on the first tool call
