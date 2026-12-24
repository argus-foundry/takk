## Why

A blocking action means an agent is stuck, but Decide only says so on the card itself, after the reviewer has opened that board and its Actions tab. A board with a stuck agent looks the same in the board list as one with routine actions.

## What Changes

- Boards with blocking items carry a marker with an icon and a count in the board list, on desktop and in the phone drawer.
- The selected board's header shows "N blocking" next to "items left"; pressing it goes to the first blocking item.
- The tab that holds a blocker says so.
- The phone board picker shows when another board has a blocker.
- Blocking items stay first in their tab, including ones that arrive while the page is open.

## Impact

Decide page only. No API, database, MCP, CLI or `embed` change.
