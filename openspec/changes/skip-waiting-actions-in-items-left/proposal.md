## Why

"Items left" says what the person can act on now, but still counts actions waiting on a trigger, which they cannot act on yet.

## What Changes

- An action with a pending trigger is left out of "items left" until the trigger is no longer pending.
- When the number is zero and actions are waiting, Decide says how many, and links to them.
- The Claude Code band's "open" number follows the same rule.
- Tab counts, rail columns, board visibility and API counts do not change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: what "items left" counts.
- `answer-delivery`: what the plugin band counts.

## Impact

`app.js`, `plugin/hooks`. No API or database change.
