## RENAMED Requirements

- FROM: `### Requirement: Owners manage kinds in Settings`
- TO: `### Requirement: Owners manage item types in Settings`

## MODIFIED Requirements

### Requirement: Settings are discoverable and extensible

The Decide header SHALL link to a responsive settings editor at `/settings`. A shared typed registry SHALL describe setting keys, labels, descriptions, types, choices, defaults, validation, apply behavior, and restart requirements.

#### Scenario: Edit existing settings

- **WHEN** the owner opens Settings from Decide
- **THEN** the page lists the address, default board mode, board name and namespace, overrides, idle-session wake, the desktop browser pane option, login service, listen address, port, event retention, and TLS file paths, and an Item types section in place of a comma-separated types field
- **AND** settings backed by launchd show actual installation state where supported

### Requirement: Owners manage item types in Settings

The Settings page SHALL include an Item types section, in standalone and embedded Settings, that lists every type in the installation catalog except deleted ones. Each row SHALL show the type's label and key and its "When and how to use it" guidance in a multi-line field the owner can save. The interface, docs and Settings errors SHALL call a type a type; the REST API, MCP tools and `config.toml` keep the name `kind`.

- Built-in types SHALL have an on/off switch and a "Reset to default" control and SHALL NOT have a delete control.
- Settings types SHALL have an on/off switch and a delete control that asks for inline confirmation and explains that deleting removes the type from every board and stops new posts while existing items stay answerable.
- Host types SHALL be read-only, show their guidance and say they were added by the host app.
- "Add type" SHALL accept a label, a namespaced key suggested from the label and guidance, and SHALL show validation errors inline.

A built-in switch, or the switch of a type first-run setup created, SHALL show on only when the type is on and in the default list; turning it on SHALL add it to the `kinds` setting when that setting omits it. Turning a type on or off SHALL keep unsaved guidance in its row. Changes SHALL apply immediately without the page's Save button. Controls SHALL be labelled, keyboard operable and themed like the rest of Settings.

The page SHALL use owner-only endpoints under `/api/v1/settings/kinds`: GET lists types, POST creates a Settings type, PATCH changes guidance, resets built-in guidance or turns a type on or off, and DELETE deletes a Settings type. They SHALL use the same session, origin and CSRF checks as other Settings writes. Invalid input SHALL return 400 with its message, and changes to a protected type SHALL return 403.

#### Scenario: Owner adds, edits and deletes a kind

- **WHEN** the owner adds "Release note" with suggested key `local/release-note`, edits its guidance, turns it off and on, and deletes it after confirming
- **THEN** each change persists across a reload
- **AND** after deletion the row is gone

#### Scenario: Owner resets a built-in kind

- **WHEN** the owner edits the decision guidance and then chooses "Reset to default"
- **THEN** the default guidance is restored and the built-in row has no delete control

#### Scenario: Host kinds are read-only

- **WHEN** an API caller has published a type and the owner opens Settings
- **THEN** its row shows the guidance read-only with "Added by the host app" and has no switch or delete control

#### Scenario: Non-owner requests are refused

- **WHEN** a request without the owner session, or a write without the CSRF token, reaches an item types endpoint
- **THEN** it is refused and the catalog is unchanged

### Requirement: Embedded hosts can mount the board's Settings page

An embedded host SHALL be able to opt in to the Settings page, its assets and the settings API on the embedded handler. The page SHALL store its values in the board's own configuration file in the host's data directory. It SHALL show only the theme and the live board defaults: default board mode, default board name, board overrides, item types and event retention. It SHALL NOT show or accept the board address, login service, idle-session wake, the desktop browser pane option, namespace, listen address, port or TLS files. Only the human principal the host names as owner SHALL read or change settings, through the existing browser session, origin and CSRF checks. Page assets SHALL use root-relative paths so a reverse proxy can serve them.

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
