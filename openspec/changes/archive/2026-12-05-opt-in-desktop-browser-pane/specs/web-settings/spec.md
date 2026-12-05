## MODIFIED Requirements

### Requirement: Settings are discoverable and extensible

The Decide header SHALL link to a responsive settings editor at `/settings`. A shared typed registry SHALL describe setting keys, labels, descriptions, types, choices, defaults, validation, apply behavior, and restart requirements.

#### Scenario: Edit existing settings

- **WHEN** the owner opens Settings from Decide
- **THEN** the page lists the address, default board mode, board name and namespace, overrides, idle-session wake, the desktop browser pane option, login service, listen address, port, event retention, and TLS file paths, and a Kinds section in place of a comma-separated kinds field
- **AND** settings backed by launchd show actual installation state where supported

### Requirement: Embedded hosts can mount the board's Settings page

An embedded host SHALL be able to opt in to the Settings page, its assets and the settings API on the embedded handler. The page SHALL store its values in the board's own configuration file in the host's data directory. It SHALL show only the theme and the live board defaults: default board mode, default board name, board overrides, item kinds and event retention. It SHALL NOT show or accept the board address, login service, idle-session wake, the desktop browser pane option, namespace, listen address, port or TLS files. Only the human principal the host names as owner SHALL read or change settings, through the existing browser session, origin and CSRF checks. Page assets SHALL use root-relative paths so a reverse proxy can serve them.

#### Scenario: Open Settings in an embedded board

- **WHEN** the host enables the Settings page and its owner opens Decide
- **THEN** Decide links to Settings and the page and its assets load from the embedded handler
- **AND** the page lists the theme and live board defaults without the standalone-only settings

#### Scenario: Reject an embedded write without an owner session

- **WHEN** a client without the owner's browser session, or without a valid origin and CSRF token, changes embedded settings
- **THEN** the API denies the request and the configuration file stays unchanged

#### Scenario: Apply saved board defaults

- **WHEN** the owner saves a board default in embedded Settings and the host later restarts with different startup defaults
- **THEN** the running service uses the saved value

#### Scenario: Reject a standalone-only setting

- **WHEN** an embedded settings write includes a hidden setting such as the port
- **THEN** the API rejects it as invalid and saves nothing

## ADDED Requirements

### Requirement: The desktop browser pane is an owner-only option, off by default

Settings SHALL offer "Open the board in the Claude desktop app's browser pane", saved server-side as `setup.desktop_pane` and off by default, with a warning beside it that Claude can operate the board as the human in that pane. Only an owner browser session passing the existing origin and CSRF checks SHALL change it. No MCP tool and no route reachable with an agent, administrator or bare human token SHALL change it. The CLI SHALL read it only to decide whether `open --print --pane` prints a link.

#### Scenario: Default off

- **WHEN** a new data directory's Settings page opens
- **THEN** the option is off and the warning is visible beside it

#### Scenario: An agent tries to turn it on

- **WHEN** a client holding an agent, administrator or bare human token sends a settings write that sets the option
- **THEN** the API denies it and the saved value is unchanged

#### Scenario: Turn it on as the owner

- **WHEN** the owner checks the option and saves
- **THEN** the value persists across a reload and in `config.toml`
