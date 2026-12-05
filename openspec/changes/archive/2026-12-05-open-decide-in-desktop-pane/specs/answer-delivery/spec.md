## MODIFIED Requirements

### Requirement: Claude Code idle wake

The Claude Code plugin SHALL bundle MCP configuration, board skills and a mod with a counts band, inline pane and `/takk` commands. Bare `/takk` and `/takk open` SHALL open Decide, `/takk status` SHALL show the item snapshot, and the band SHALL show a clickable view-board action that runs the same open path while the board is reachable and the plugin is enabled. The mod SHALL use bounded single-flight polling and backoff. It SHALL coalesce wakes, fence stale callbacks after restart or reload, and submit a fixed fetch hint only at an idle, empty composer with no modal or queued human input. Wake attempts MUST NOT acknowledge feedback or include human-authored prompt text.

The service SHALL persist wake claims scoped to the notice recipient and board. A claim SHALL survive restarts and remain separate from acknowledgment. A mod that knows its hint did not enter the session SHALL be able to release its own claim. An uncertain attempt SHALL leave its claim in place and its notice pending for the next pull.

#### Scenario: The human is typing when an answer arrives

- **WHEN** A poll returns a pending answer while the composer contains input
- **THEN** The mod preserves the input and waits until the composer can safely receive a fixed hint

#### Scenario: One answer is polled repeatedly

- **WHEN** A pending notice stays unacknowledged across several polls
- **THEN** The mod wakes the session at most once for that notice ID and leaves acknowledgment to the agent

#### Scenario: A reload races a poll

- **WHEN** An old poll returns after a new mod instance starts
- **THEN** The stale callback cannot submit a hint and the answer remains recoverable

#### Scenario: The host reports that it is waiting for the human

- **WHEN** The composer is empty but the host reports a dialog or other required input
- **THEN** The mod keeps feedback pending and does not submit a hint

#### Scenario: Two mod instances race to wake the same recipient

- **WHEN** Both instances poll the same pending notice and claim it before submitting a hint
- **THEN** At most one instance can claim the notice and the original notice remains pending until the recipient acknowledges it

#### Scenario: The human runs the open command

- **WHEN** the human runs `/takk`, `/takk open` or presses the band's view-board action
- **THEN** the mod opens Decide through the CLI or, in the desktop app, its browser pane, reports only whether Decide opened, and never shows or logs the review link.

#### Scenario: The board is unreachable or the plugin is disabled

- **WHEN** the band renders while the board is unreachable or the plugin is disabled
- **THEN** it shows no view-board action.

## ADDED Requirements

### Requirement: Open Decide in the desktop browser pane

When the session draws on the Claude desktop app and its built-in browser MCP server is connected, the open action (bare `/takk`, `/takk open` and the band's view-board action) SHALL obtain a one-use review link from the CLI without opening a browser and SHALL open it in the browser pane through the server's `preview_start` tool. The mod SHALL hold the link only in memory and SHALL NOT place it in the band, a toast, a command reply, the transcript or a log. If any step fails, including a missing desktop surface, an unavailable browser server, a refused or failed call or a CLI failure, the mod SHALL fall back to the CLI's own open path. Terminal-only sessions SHALL use the CLI open path unchanged.

#### Scenario: Open in the desktop app

- **WHEN** the human runs `/takk` in a desktop session whose browser server is connected
- **THEN** the mod calls `preview_start` with the review link from the CLI and replies that Decide opened in the browser pane, without the link

#### Scenario: The browser pane cannot be used

- **WHEN** the browser server is missing, refuses the call or returns an error
- **THEN** the mod runs the CLI open path and reports its outcome without the link

#### Scenario: Terminal session

- **WHEN** the session has only the terminal surface
- **THEN** the mod runs the CLI open path and never calls the browser server
