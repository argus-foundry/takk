## Why

In the Claude desktop app, "view board" and bare `/takk` open Decide in an external browser, pulling the person out of the app. The app has a built-in browser pane that a mod can drive through the connected browser MCP server.

## What changes

- When the session draws on the desktop app and its built-in browser server is connected, `/takk`, `/takk open` and the band's view-board action get a one-use review link from the CLI without opening a browser, hold it only in memory, and open it in the browser pane.
- Any failure (no desktop surface, no browser server, a refused call, an error result, a CLI failure) falls back to the existing CLI open path in the external browser.
- The link never appears in the band, toasts, command replies or logs. Decide consumes the link on first page load, and it expires after 90 seconds if never loaded.
- Terminal sessions are unchanged.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the open command opens the browser pane in the desktop app.

## Impact

`plugin/hooks`, plugin tests, README, quickstart docs and `RELEASE.md`. The plugin manifest version is bumped so installed plugins update.
