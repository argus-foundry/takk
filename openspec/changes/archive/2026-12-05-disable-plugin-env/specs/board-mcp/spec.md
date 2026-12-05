## ADDED Requirements

### Requirement: Plugin opt-out

The product-prefixed `PLUGIN_DISABLED` environment variable, set to `1`, `true` or `yes` in any case, SHALL turn the Claude Code plugin off for that session. The `mcp` subcommand SHALL then connect over stdio, expose no tools and return instructions saying the board plugin is disabled in this environment, without reading a credential or contacting the daemon. The plugin's band SHALL render nothing, and its hooks SHALL make no HTTP calls, register no command and start no timer or service. Any other value SHALL leave the plugin on.

#### Scenario: A host disables the plugin for its sessions

- **WHEN** A Claude Code session starts with the opt-out variable set to `true`
- **THEN** The band renders nothing and the mod makes no HTTP calls
- **AND** The MCP server lists no tools and its instructions say the board plugin is disabled

#### Scenario: The variable is unset or false

- **WHEN** The opt-out variable is unset or set to `0`
- **THEN** The plugin behaves as before
