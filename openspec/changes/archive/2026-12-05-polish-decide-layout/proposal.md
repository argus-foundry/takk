## Why

Aaron's screen recording of Decide showed four layout problems. The "Show N empty boards" row looks like another board. The ⋯ board menu next to the title is too conspicuous. "Show deferred (0)" and "Show history" fill the tab row on boards that have neither. At phone width the header crowds the totals, return link, settings gear and shortcuts button together.

## What Changes

- The empty-boards control becomes a small "Show empty boards" switch at the bottom of the rail and phone drawer, with the Archived boards disclosure directly above it.
- The ⋯ board menu moves to the end of the tab row (at phone width, the end of the title row) and gains "Show history" / "Hide history". The separate history button is removed.
- "Show deferred (N)" shows only when the board has a deferred item, or while deferred items are shown.
- At 600 CSS pixels and narrower, the totals, return link, settings and shortcuts fold into one Menu button. The board pager stays.

## Capabilities

### Modified Capabilities

- `decide-page`: empty-boards switch, board menu placement, history in the menu, deferred visibility and the narrow header menu.

## Impact

`internal/api/static` (Decide page markup, script and styles), browser e2e tests, `docs/decide.md` and RELEASE.md. No API, MCP, storage or embedding-host change.
