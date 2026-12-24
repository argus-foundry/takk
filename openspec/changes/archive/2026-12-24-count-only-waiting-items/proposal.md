## Why

"Items left" in Decide added up every tab, so a board with 7 decisions, 6 FYIs, 15 actions, 3 todos and 49 tasks said 80 items were left. Tasks are the agents' running list and todos are deferred work, so only 28 needed the person.

## What changes

- "Items left" counts only what is waiting on the person: open items that are not of a quiet kind (todo is quiet) and not Tasks.
- Deferred items are never counted, including while they are shown.
- Decide opens on a board with something waiting before one holding only todos, and an empty tab on such a board says nothing is waiting.
- The Claude Code plugin's band and pane "open" number follows the same rule.
- Tab counts, rail columns, board visibility and API counts do not change.

## Capabilities

### Modified capabilities

- `decide-page`: What "items left" counts and which board opens first.
- `answer-delivery`: What the plugin band counts.

## Impact

`app.js`, the site demo copy, `plugin/hooks/connect.ts`. No API or database change.
