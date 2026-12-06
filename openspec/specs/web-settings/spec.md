# web-settings Specification

## Purpose

Give the local owner one place to find and manage board and server preferences. Share setting definitions across the editor, API, and onboarding.
## Requirements
### Requirement: Settings are discoverable and extensible

The Decide header SHALL link to a responsive settings editor at `/settings`. A shared typed registry SHALL describe setting keys, labels, descriptions, types, choices, defaults, validation, apply behavior, and restart requirements.

#### Scenario: Edit existing settings

- **WHEN** the owner opens Settings from Decide
- **THEN** the page lists the address, default board mode, board name and namespace, overrides, idle-session wake, the desktop browser pane option, login service, listen address, port, event retention, and TLS file paths, and an Item types section in place of a comma-separated types field
- **AND** settings backed by launchd show actual installation state where supported

### Requirement: Settings are restricted to the owner

The settings API SHALL require an owner browser session. Settings writes SHALL also pass the existing origin and CSRF checks.

#### Scenario: Reject unauthorized requests

- **WHEN** an unauthenticated or non-owner client requests settings or a write fails the origin or CSRF check
- **THEN** the API denies the request and configuration stays unchanged

### Requirement: Settings are validated, saved, and applied

The service SHALL validate updates before writing TOML, preserve unrelated keys and comments where practical, and apply preferences live where possible. The editor SHALL display an exact restart command for changes that require a restart.

#### Scenario: Save and reopen

- **WHEN** the owner changes a live board default in Chromium and reloads the page
- **THEN** the edit appears in the page and is reflected in the persisted configuration and running defaults

#### Scenario: Save a restart-only preference

- **WHEN** the owner saves a valid listener change
- **THEN** the running listener continues serving and the editor shows the command to restart it

#### Scenario: Change login service state

- **WHEN** the owner enables or disables the login service
- **THEN** the existing CLI service lifecycle installs or uninstalls the launchd job

### Requirement: The web interface supports a saved theme

The registry SHALL offer Prism, Sparse, Bookish, Springtime, Ink, Terminal, Afterglow, Brassworks, System, and available custom themes. Prism SHALL preserve the existing purple glass design and be the default when the setting is absent. The service SHALL persist the theme with its other settings per data directory and apply it across its web pages in standalone and embedded deployments. Embedded hosts SHALL be able to configure built-in and custom themes through additive Go controls and MAY mount the board's own Settings page.

#### Scenario: Open pages with a saved theme

- **WHEN** a browser opens a board, Decide, Settings, or a Settings page in first-run onboarding
- **THEN** the saved theme applies before first paint

#### Scenario: Follow system appearance

- **WHEN** System is active and the browser's preferred color scheme changes
- **THEN** the current page updates between the light Sparse theme and the dark Prism theme without a reload

### Requirement: Settings provides an instant theme preview

The Settings editor SHALL show labelled swatches for every choice, preview the selected theme without a reload, and save the choice through the shared settings API.

#### Scenario: Preview and save a palette

- **WHEN** the owner selects a palette in Settings
- **THEN** the page immediately previews it
- **AND** saving the form persists the choice across reloads and service restarts

### Requirement: Themes define complete visual styles

Each theme SHALL define the full set of semantic CSS tokens for color, typography, spacing, shape, shadows, and blur. Body and component text SHALL meet WCAG AA contrast. Ink SHALL meet AAA contrast for body text and provide prominent focus indicators. The themes SHALL use local fonts and keep pages usable on phone widths.

Afterglow SHALL use neon magenta and cyan, chamfered edges, display typography and restrained glow. Brassworks SHALL use walnut surroundings, aged parchment surfaces, brass and copper controls, riveted double rules and slab or serif headings.

#### Scenario: Browse colored elements in a palette

- **WHEN** a browser renders decision options, kind chips, unread markers, buttons, inputs, code, or empty and demo states
- **THEN** the elements use their palette colors for content, surfaces, and focus indicators

### Requirement: Owners can create and manage derived visual themes

Each custom theme SHALL be a TOML file under the data directory's `themes/` folder with a name, a built-in base, and a sparse token table. Unset tokens SHALL inherit from the base. Standalone Settings SHALL let the owner preview, select, and delete a custom theme, and SHALL provide a copyable prompt for agent authoring. Settings SHALL show a non-blocking AA contrast warning when the saved theme fails the contrast check.

#### Scenario: Select a custom theme

- **WHEN** the owner chooses an installed custom theme in Settings
- **THEN** the page immediately previews its inherited and overridden styles
- **AND** saving the form sets it as the service's theme

#### Scenario: Edit or repair a custom theme on disk

- **WHEN** the owner edits a custom theme file outside the app and reloads
- **THEN** valid values render with the inherited tokens
- **AND** an invalid theme is listed with the validation error and uses its base style

### Requirement: Custom style input is validated before rendering

The service SHALL validate every token override against its type, reject CSS injection and unknown tokens, and emit only validated style declarations. Browser deletion SHALL require the existing owner, origin and CSRF checks.

#### Scenario: Reject an unsafe override

- **WHEN** a request or file includes a token whose value could escape its CSS declaration or load an external resource
- **THEN** the unsafe style is never rendered
- **AND** a request to store the override is rejected without modifying the previous file

### Requirement: Agents can author themes through standalone MCP

The plugin SHALL provide a theme authoring skill and standalone MCP SHALL expose `theme_schema`, `theme_validate`, `theme_install`, and `theme_list`. The schema SHALL come from the same token registry the service validates against. Validation SHALL report errors and contrast warnings without writing. Installation SHALL require an authorized author, refuse to overwrite unless explicitly requested, and optionally activate the theme using the same persisted setting as Settings.

#### Scenario: Install and activate a theme from a prompt

- **WHEN** an authorized agent validates and installs a derived theme with activation enabled
- **THEN** the service stores the TOML theme under its data directory and updates the registry preference
- **AND** the installed theme appears in Settings and renders on the next page load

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

### Requirement: Embedded hosts can add host-owned settings

An embedded host MAY supply a backend that adds fields to the Settings page. Host field keys SHALL start with `host.`. The board SHALL route those keys to the host backend and SHALL save its own keys only if the host accepts its update. A host validation error SHALL be returned as invalid input with the host's message. A host restart message SHALL appear in the restart notice when a host field has a pending restart.

#### Scenario: Save a host field

- **WHEN** the owner changes a host field and a board field in one save
- **THEN** the host backend receives only the host key and the board saves its own key

#### Scenario: Host rejects a value

- **WHEN** the host backend rejects its update
- **THEN** the API returns the host's message as invalid input and the board saves nothing

### Requirement: Embedded Settings owns the display name

The embedded Settings page SHALL show the owner's display name. Saving it SHALL store the name in the board's own configuration file and SHALL update the owner's display name immediately. The name SHALL be required and at most 256 bytes.

#### Scenario: Change the display name

- **WHEN** the owner saves a new display name in embedded Settings
- **THEN** the page shows the new name and the owner's responses use it without a restart

#### Scenario: Reject a blank display name

- **WHEN** the owner saves a blank display name
- **THEN** the API rejects it as invalid and saves nothing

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

