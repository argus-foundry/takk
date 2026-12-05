## Why

An app that launches Claude Code sessions with its own board integration needs a way to keep the standalone board plugin out of those sessions. Today the plugin's band, hooks and MCP server run in every session where it is installed.

## What changes

- A product-prefixed `PLUGIN_DISABLED` environment variable (`TAKK_PLUGIN_DISABLED`), when set to `1`, `true` or `yes` in any case, turns the plugin off for that session.
- The mod renders no band, makes no HTTP calls, registers no command and starts no timer or service.
- The `mcp` subcommand connects over stdio, exposes no tools and tells the agent the board plugin is disabled in this environment, without reading a credential or contacting the daemon.
- The band label reads `takk board:` instead of `board:`.

## Capabilities

### New capabilities

### Modified capabilities

- `board-mcp`: the stdio `mcp` subcommand honors the opt-out variable.

## Impact

`cmd/takk/mcp.go`, `internal/mcp`, `plugin/hooks`, plugin tests, README, `docs/scripts.md` and `RELEASE.md`. The plugin manifest version is bumped so installed plugins update.
