## Context

Decide renders the rail, board heading and tab row from `internal/api/static/app.js`. The header controls are server-rendered in `decide.html`; the settings link exists only when the host enables it.

## Goals / Non-Goals

**Goals:** quieter controls, no empty or zero-count controls, a calm phone header, and unchanged keyboard and screen-reader access.

**Non-Goals:** changing what archive or history do, moving Show deferred into the board menu, or changing the phone queue sheet.

## Decisions

- **D1 Switch, not row.** The empty-boards control is a `role="switch"` button (`aria-checked`, accessible name "Show empty boards, N") inside a sticky rail footer. The Archived boards disclosure sits above it in the same footer so both stay reachable while the board list scrolls.
- **D2 One toolbar menu.** `boardMenuControl` builds the ⋯ menu from its items (history when available, Remove board when allowed) and returns nothing when there are none, so a host board with no history has no ⋯. It uses a roving menu pattern with Escape and Tab closing it.
- **D3 Phone placement.** The tab strip fills the row at phone width and the e2e checks require every tab to fit, so the ⋯ rides at the end of the title row there instead of beside the tabs. The choice is made at render time and the page re-renders when the breakpoint changes.
- **D4 Deferred only when useful.** The tab row control renders when `deferredCount()` is above zero or deferred items are shown. The phone queue sheet already follows this rule.
- **D5 Header menu by relocation.** At 600px and narrower, the existing `#tally`, `#return-link`, `#settings-link` and `#help-open` nodes move into a `#header-menu` panel and move back when the window widens, so every ID, handler and test hook survives. The panel is a labelled group opened by a disclosure button (`aria-expanded`, `aria-controls`), not an ARIA menu, because it holds a status line, links and buttons.
- **D6 Solid panels.** The board menu and header panel layer the dialog colour over the page background so card text doesn't show through translucent themes.

## Risks / Trade-offs

- On a phone the board ⋯ comes after the tabs in focus order but is drawn above them, in the title row. Focus order stays logical; it is only a visual difference.
- Hiding Show deferred means the `D` shortcut does nothing on boards with no deferred items.
