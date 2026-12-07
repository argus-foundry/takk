## Why

On a real install, a v1.4.0 to v1.4.1 update ended with "takk v1.4.1 is up to date.", which does not say that anything happened. The guidance also tells people to restart Claude Code, although `/reload-plugins` loads an updated plugin and reconnects its MCP server.

## What Changes

- `takk update` ends an update by naming the old and new release and whether it restarted the server. It says "is up to date" only when it changed nothing, including when it only had to restart an older server.
- The plugin-behind message, the recovery guidance for missing board tools, the launcher's messages and the docs say `/reload-plugins` instead of restarting or reconnecting from `/mcp`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-updates`: what `update` reports, and the step after a plugin update.
- `easy-quickstart`: the recovery step when board tools are missing.

## Impact

`cmd/takk/update.go`, `plugin/scripts/board-cli.sh`, two plugin skills, docs and release notes. Plugin and release 1.4.2. No REST, MCP tool or `embed` API change.
