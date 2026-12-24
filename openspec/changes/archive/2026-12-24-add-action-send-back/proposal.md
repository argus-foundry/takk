## Why

An action has only Done. A person who cannot or will not do the step has to leave a note, which queues a plain comment. Nothing says so, and the action stays in their queue as if they still owe it.

## What Changes

- The built-in action kind gains version 2 with a `returned` state and a human `send_back` transition that needs a reason: a note, an annotation or a reply image.
- A sent-back action is not resolved. It stops counting as waiting on the person and shows as sent back with the reason.
- An authored edit returns it to open and unread. The agent can also resolve it as done, or dismiss it when it has been replaced or is no longer needed.
- The person can still mark it Done, and a plain note stays a comment.
- Open actions pinned to version 1 move to version 2 when the database is opened.
- Item counts gain `returned`; `open`, `deferred` and `ready` leave sent-back items out.

Todos are out of scope.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `board-items`: send-back state, reason, counts, reopening and the upgrade of open actions.
- `decide-page`: the Send back control and the sent-back card.
- `answer-delivery`: a notice that cannot be read as Done or a plain comment.
- `board-mcp`: what agents are told to do with a sent-back action.

## Impact

Hosts that map action states, transition keys, receipt results or counts need to handle `returned`, `send_back`, `dismiss`, `sent_back` and `ItemCounts.returned`. The database schema version advances, so an older binary refuses to open an upgraded database.
