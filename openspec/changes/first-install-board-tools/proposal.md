## Why

On a fresh install, the Claude Code session that runs quickstart never gets the board tools. The plugin starts its MCP server when the session starts, before quickstart has installed the CLI, so the launcher exits with "The board CLI is missing" and Claude Code does not start a failed server again. The agent finds no tools and improvises around them.

## What Changes

- The plugin's MCP launch installs the matching release itself when no CLI can be found, then serves. The tools are there from the first session; calls ask for quickstart until the service runs.
- The stdio MCP server writes the replies to requests it has read before it exits on end of input. Today a piped request gets no output at all.
- The quickstart and board usage skills say how to reconnect when the tools are still missing, and not to work around them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `easy-quickstart`: the MCP launch may download when no CLI exists; skills explain recovery.
- `board-mcp`: stdio replies survive end of input.
- `release-updates`: a first install is the one MCP download without a managed binary, and is not subject to the hour's wait after a failure.

## Impact

- `plugin/scripts/board-cli.sh`, `plugin/skills/{quickstart,board-usage}`, `internal/mcp`.
- Installing the plugin now downloads the checksum-verified CLI into `~/.<product>/bin` at the first session start, not only when quickstart runs. No service is started and no board data is created by that launch.
- Release v1.4.1.
