## Why

Actions have Send back since v1.15.0. A todo the person will not take on has only Done, Dropped or a plain comment: none says "not done, and here is why, over to you".

## What Changes

- The built-in todo kind gains version 4 with a `returned` state and a human `send_back` transition from `open` that needs a reason.
- A sent-back todo behaves like a sent-back action: unresolved, waiting on the agent, the reason on the item, returned to open and unread by an authored edit.
- From `returned` the person can Done, Drop, Start it or comment. The agent can done, dropped or dismiss.
- Open todos pinned to versions 1 to 3 move to version 4 when the database is opened.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `board-items`: the todo state machine and the upgrade of open todos.
- `decide-page`: Send back on todo cards.
- `answer-delivery`: the notice for a sent-back todo.
- `board-mcp`: instructions that cover todos.

## Impact

No table or column changes. Moving open todos needs one data migration, which advances the database version, so an older binary refuses to open an upgraded database. Hosts that map todo states or transition keys need to handle `returned`, `send_back` and `dismiss` on todos.
