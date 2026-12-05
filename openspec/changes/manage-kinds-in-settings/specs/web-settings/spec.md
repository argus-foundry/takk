## MODIFIED Requirements

### Requirement: Settings are discoverable and extensible

The Decide header SHALL link to a responsive settings editor at `/settings`. A shared typed registry SHALL describe setting keys, labels, descriptions, types, choices, defaults, validation, apply behavior, and restart requirements.

#### Scenario: Edit existing settings

- **WHEN** the owner opens Settings from Decide
- **THEN** the page lists the address, default board mode, board name and namespace, overrides, idle-session wake, login service, listen address, port, event retention, and TLS file paths, and a Kinds section in place of a comma-separated kinds field
- **AND** settings backed by launchd show actual installation state where supported

## ADDED Requirements

### Requirement: Owners manage kinds in Settings

The Settings page SHALL include a Kinds section, in standalone and embedded Settings, that lists every kind in the installation catalog except deleted ones. Each row SHALL show the kind's label and key and its "When and how to use it" guidance in a multi-line field the owner can save.

- Built-in kinds SHALL have an on/off switch and a "Reset to default" control and SHALL NOT have a delete control.
- Settings kinds SHALL have an on/off switch and a delete control that asks for inline confirmation and explains that deleting removes the kind from every board and stops new posts while existing items stay answerable.
- Host kinds SHALL be read-only, show their guidance and say they were added by the host app.
- "Add kind" SHALL accept a label, a namespaced key suggested from the label and guidance, and SHALL show validation errors inline.

A built-in switch, or the switch of a kind first-run setup created, SHALL show on only when the kind is on and in the default list; turning it on SHALL add it to the `kinds` setting when that setting omits it. Turning a kind on or off SHALL keep unsaved guidance in its row. Changes SHALL apply immediately without the page's Save button. Controls SHALL be labelled, keyboard operable and themed like the rest of Settings.

The page SHALL use owner-only endpoints under `/api/v1/settings/kinds`: GET lists kinds, POST creates a Settings kind, PATCH changes guidance, resets built-in guidance or turns a kind on or off, and DELETE deletes a Settings kind. They SHALL use the same session, origin and CSRF checks as other Settings writes. Invalid input SHALL return 400 with its message, and changes to a protected kind SHALL return 403.

#### Scenario: Owner adds, edits and deletes a kind

- **WHEN** the owner adds "Release note" with suggested key `local/release-note`, edits its guidance, turns it off and on, and deletes it after confirming
- **THEN** each change persists across a reload
- **AND** after deletion the row is gone

#### Scenario: Owner resets a built-in kind

- **WHEN** the owner edits the decision guidance and then chooses "Reset to default"
- **THEN** the default guidance is restored and the built-in row has no delete control

#### Scenario: Host kinds are read-only

- **WHEN** an API caller has published a kind and the owner opens Settings
- **THEN** its row shows the guidance read-only with "Added by the host app" and has no switch or delete control

#### Scenario: Non-owner requests are refused

- **WHEN** a request without the owner session, or a write without the CSRF token, reaches a kinds endpoint
- **THEN** it is refused and the catalog is unchanged
