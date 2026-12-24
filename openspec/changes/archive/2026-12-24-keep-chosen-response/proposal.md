## Why

A person wrote a note on an action, chose Done, and the action came back open with "Comment sent · still open". Response buttons toggle, so pressing Done on an already chosen Done (after reopening the folded card, or by pressing 1 on it) queues the note alone as a comment. Nothing says so, and after the submit the comment they sent is not shown, so it reads as lost.

## What changes

- Pressing a response button, by click, tap or key, always leaves that response chosen. Only Clear queued response, Undo or X removes it.
- A queued card, its folded line and the Queued responses page say in words what will be sent, such as "Done, with your note" or "Comment only · stays open".
- An item that stays open after a comment shows what the person sent, including after a reload. It is read from the stored receipts.

## Capabilities

### Modified capabilities

- `decide-page`: how response buttons behave, what a queued response says, and showing sent comments.
- `board-api`: the item list can include the caller's sent comments.

## Impact

`app.js`, `transport.js`, `style.css`, the site demo copy, the item list in the board service and REST API, and the browser checks. No database schema change.
