## Context

A mod cannot host a web page, but `$.mcp.call(server, tool, args)` calls a connected MCP server's tool without a prompt. In the desktop app the built-in browser is the `Claude_Browser` server, and its `preview_start({ url })` opens a tab in the pane.

## Decisions

- **Detection:** require the `desktop` surface, then `$.mcp.connect` for the browser server by its tool-name spelling and its display spelling. A refusal or throw means fall back.
- **Link handling:** the desktop path runs `takk open --print`, which mints the link and prints it. The mod keeps stdout in a local variable, checks it is a single http(s) URL line and passes it only to `preview_start`. It is never returned, toasted, logged or stored.
- **Fallback:** any error, including an error result from `preview_start`, runs the existing `takk open` path, which mints a fresh link. The abandoned link expires on its own within 90 seconds. Error content from the browser server is never echoed, because it can contain the URL.
- **Tradeoff:** the session's model can read pane tab URLs, and other hooks can see the `$.mcp.call` arguments. The link is a one-use ticket that Decide exchanges on first load and then strips from the address bar, so a read after load is useless. A read in the short window before the page loads, or of a link whose page never loaded, is the residual exposure, bounded by the 90-second lifetime.

## Verification limits

The session that built this had no desktop browser server, so the pane call is covered by simulated-engine tests and the live pane test is a manual step.
