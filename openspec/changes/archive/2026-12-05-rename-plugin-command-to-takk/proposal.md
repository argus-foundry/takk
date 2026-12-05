## Why

The plugin's `/board` slash command collides with other plugins and names a generic concept. Users should reach Takk with `/takk`.

## What Changes

- The Claude Code plugin registers `/takk` (derived from the product constant) instead of `/board`, with no `/board` alias.
- Docs, README and release notes use `/takk`. The plugin manifest version is bumped so `claude plugin update` replaces a stale `/board`.

## Capabilities

### Modified Capabilities

- `answer-delivery`: the Claude Code idle wake requirement names the `/takk` command.

## Impact

`plugin/hooks/register.tsx`, `plugin/.claude-plugin/plugin.json`, README, docs/quickstart.md, RELEASE.md.
