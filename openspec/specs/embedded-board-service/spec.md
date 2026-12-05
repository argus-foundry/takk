# Embedded board service

## Purpose

Go applications can host and call a board service using a pinned module release.
## Requirements
### Requirement: Embedded board server

The module SHALL expose an HTTP handler for REST, MCP, Decide assets and health, and a method to close its database. Embedded servers SHALL leave the root path unregistered by default and SHALL start without standalone lifecycle files or onboarding. Embedded servers SHALL mount the Settings page only when the host enables it.

#### Scenario: Host mounts the board server

- **WHEN** a host opens an embedded instance in a fresh directory
- **THEN** the existing board routes are available and the root returns 404 unless the host enables the redirect
- **AND** Decide only links to settings when a Settings page is mounted
- **AND** the host can shut down HTTP and close the instance

#### Scenario: Host enables the Settings page

- **WHEN** a host opens an embedded instance with the Settings page enabled
- **THEN** `/settings` and its assets are served and Decide links to Settings

### Requirement: Administrator bootstrap

Bootstrap SHALL register an administrator and a named human principal, and return their identifiers and an administrator token for the caller to persist. When the host enables the Settings page and the owner has saved a display name there, bootstrap SHALL keep the saved name instead of the host-supplied name.

#### Scenario: Host restarts with its saved token

- **WHEN** bootstrap runs again for the same principals and supplies the saved token
- **THEN** it returns the same identifiers and token

#### Scenario: Host restarts after the owner renamed themselves

- **WHEN** the owner saved a display name in embedded Settings and the host bootstraps again with a different human name
- **THEN** the human principal keeps the saved display name

### Requirement: Typed REST client

The module SHALL expose typed, context-aware operations for every versioned REST route and preserve API error codes and messages.

#### Scenario: Client completes a board workflow

- **WHEN** a client posts and lists an item, submits a response and reads the resulting inbox notice
- **THEN** it can perform the workflow with public Go types and context-aware calls

### Requirement: Module version

The CLI and health endpoint SHALL report the module version, including a release build override.

#### Scenario: Release build supplies a version

- **WHEN** a release build sets the exported version through linker flags
- **THEN** the health response and version command report that value

### Requirement: Host task boards

The module SHALL accept an optional host task-board configuration with a task kind and a board external-key prefix, and SHALL render both into the Decide page. The kind SHALL be a namespaced custom kind key. The prefix SHALL be 1 to 64 printable non-space ASCII characters and SHALL NOT end with a digit. Opening an embedded instance with an empty or invalid kind or prefix SHALL fail with an invalid-input error that names the field. Without the configuration, the Decide page SHALL carry no task-board settings.

#### Scenario: Host configures task boards

- **WHEN** a host opens an embedded instance with a valid task kind and external-key prefix
- **THEN** the Decide page carries that kind and prefix

#### Scenario: Host omits task boards

- **WHEN** a host opens an embedded instance without task boards
- **THEN** the Decide page carries an empty task kind and prefix

#### Scenario: Host passes an invalid task-board configuration

- **WHEN** a host opens an embedded instance with an empty or built-in kind, or an empty, too long, space-containing or digit-ending prefix
- **THEN** opening fails with an invalid-input error that names the field and no instance is returned

