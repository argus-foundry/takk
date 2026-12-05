## Context

The plugin has three surfaces: a band and hooks (TypeScript mod) and a stdio MCP server (`takk mcp`). A host launching Claude Code sessions needs one switch for all three.

## Decisions

- **One variable, read per surface.** The mod reads `TAKK_PLUGIN_DISABLED` through `$.env.get` with a literal name, as the plugin loader requires. `takk mcp` reads it through the brand's environment prefix. Both accept `1`, `true` or `yes`, case-insensitive, trimmed.
- **MCP exposes no tools instead of exiting.** Exiting at startup would show an MCP connection error in Claude Code. A server with no tools and an instruction saying the plugin is disabled connects cleanly.
- **Fail enabled.** If the mod cannot read the environment, it behaves as enabled. The opt-out is explicit.
