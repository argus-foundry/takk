## MODIFIED Requirements

### Requirement: Open Decide in the desktop browser pane

When the owner has turned on the desktop browser pane in Settings, the session draws on the Claude desktop app and its built-in browser MCP server is connected, the open action (bare `/takk`, `/takk open` and the band's view-board action) SHALL obtain a one-use review link from the CLI without opening a browser, using `open --print --pane`, which prints a link only while the setting is on and SHALL open it in the browser pane through the server's `preview_start` tool. The mod SHALL hold the link only in memory and SHALL NOT place it in the band, a toast, a command reply, the transcript or a log. If any step fails, including the setting being off or unreadable (which SHALL mean off and SHALL NOT touch the browser server), a missing desktop surface, an unavailable browser server, a refused or failed call or a CLI failure, the mod SHALL fall back to the CLI's own open path. Terminal-only sessions SHALL use the CLI open path unchanged.

#### Scenario: Open in the desktop app

- **WHEN** the human runs `/takk` in a desktop session whose browser server is connected and the setting is on
- **THEN** the mod calls `preview_start` with the review link from the CLI and replies that Decide opened in the browser pane, without the link

#### Scenario: The browser pane cannot be used

- **WHEN** the browser server is missing, refuses the call or returns an error
- **THEN** the mod runs the CLI open path and reports its outcome without the link

#### Scenario: Terminal session

- **WHEN** the session has only the terminal surface
- **THEN** the mod runs the CLI open path and never calls the browser server

#### Scenario: The setting is off or cannot be read

- **WHEN** the setting is off (the default) or the CLI cannot read it
- **THEN** the mod opens Decide in the external browser through the CLI open path and never connects to or calls the browser server
