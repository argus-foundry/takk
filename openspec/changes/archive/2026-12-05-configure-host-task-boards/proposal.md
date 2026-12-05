## Why

Decide hard-codes one embedding host's task kind and board external-key format. Standalone installs therefore carry a Tasks tab and a Tasks rail group that nothing in the standalone product can fill, and the board's shipped code, specs and docs name a specific host app. Any embedding host should be able to opt in to task boards with its own kind and key format, and a standalone board should not show them at all.

## What changes

- Add an opt-in `embed.Options.TaskBoards` with the host's task kind and board external-key prefix. `embed.New` rejects an empty or invalid kind or prefix.
- Render the configured kind and prefix into the Decide page. Decide reads them instead of built-in constants.
- With task boards configured, Decide keeps today's Tasks tab and flat Tasks rail group. A board belongs to the group when its external key is the prefix followed by a positive integer.
- Without task boards, Decide shows no Tasks tab and no Tasks group, and lists boards as a plain hierarchy.
- Remove remaining host-app names from tests, docs and project context, and document the scripts, Makefile targets and release steps.

## Capabilities

### New capabilities

### Modified capabilities

- `decide-page` groups task boards and shows the Tasks tab only for a host-configured task kind and external-key prefix.
- `embedded-board-service` accepts and validates the host's task-board option.

## Impact

The change affects the `embed` package, server and API wiring, the Decide page scripts, tests and docs. Hosts that relied on the built-in task kind and key format must set `embed.Options.TaskBoards` to keep the Tasks tab and group. Standalone installs lose an always-empty Tasks tab.
