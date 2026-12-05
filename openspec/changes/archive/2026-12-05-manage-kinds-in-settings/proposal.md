## Why

Kinds are the categories agents file board items under. Today the human can only type a comma-separated list of kind keys on the Settings page. There is no way to describe a kind, turn one off, or remove a custom kind, and the guidance that tells agents when to use each kind only reaches agents that remember to call `board_kinds`. The human should manage kinds in one place, write for each one when and how agents should use it, and every connected agent should receive that guidance automatically.

## What changes

- Add an installation-wide kind catalog to the board service. Each kind has an origin: built-in (decision, fyi, action, todo), created in Settings, or published by an embedding host through the API. The catalog records whether a kind is turned off, whether a Settings kind is deleted, and the owner's guidance for built-in kinds.
- A turned-off kind is hidden on every board and new posts of it are rejected with an error that names the Settings control. Turning it on again restores it on boards whose list includes it. A deleted Settings kind is removed from every board list, but existing items keep their stored version and can still be answered and closed.
- Replace the comma-separated kinds field on the Settings page with a Kinds section. Each row shows the label, key and editable "When and how to use it" guidance. Built-in kinds can be turned on or off and reset to their default guidance, but not deleted. Settings kinds can also be deleted after an inline confirmation. Host kinds are read-only. The owner can add a kind with a label, a key suggested from the label, and guidance.
- Add owner-only REST endpoints under `/api/v1/settings/kinds` for the Settings page, for both standalone and embedded Settings.
- Generate the MCP server instructions returned at initialize from the current enabled kinds and the core board-usage rules, so clients put the guidance in context without a tool call. `board_kinds` stays the live source.
- Rewrite the built-in kinds' default guidance in the words agents already see in the board-usage skill, and make the skill defer to the instructions and `board_kinds`.

## Capabilities

### New capabilities

### Modified capabilities

- `board-items`: installation-wide kind catalog with origins, on/off, deletion of Settings kinds and owner guidance.
- `board-mcp`: server instructions generated from the enabled kinds; usage skill defers to them.
- `web-settings`: Kinds section and its owner-only REST endpoints replace the comma-separated kinds field.

## Impact

Affected code: `internal/board` (catalog, migrations in `internal/store`), `internal/api` (settings kinds endpoints, Settings page assets), `internal/mcp` (instructions for HTTP and stdio proxy), `plugin/skills/board-usage`, docs and tests. The `kinds` configuration key keeps working as the default list for boards without their own list. Hosts that publish kinds through the API keep full control of them.
