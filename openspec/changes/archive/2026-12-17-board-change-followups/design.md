## Context

The board-change-highlight change records a comparison for every material authored edit and marks it pending whenever the edit leaves the item unread. Decisions only become read through Mark read, so an item edited before the human ever saw it showed a comparison against a version they never saw.

## Decisions

- **Seen before the edit.** The service treats the human as having seen the item when it was read, when an earlier edit is still pending (that edit was itself flagged), or when the edit reopens an answered decision. Only then does the edit set `change_unread`, and the item records `change_after_read`.
- **Comparison still recorded.** The service records the comparison for every material edit, so authors and a queued draft in Decide can still see what changed. Decide shows it on a card only when `change_after_read` is set or a queued draft predates the edit.
- **Reopen unarchives.** Reopening asks the human again, so it follows the post rule and records the board event reason `reopen`.
- **Disabled Submit tooltip.** The queue's Submit and Submit & close buttons replace their tooltip with the first reason that applies: sending, expired session, answer in progress, view-only session, nothing queued, a changed item to reconfirm, or missing required notes.

## Risks / Trade-offs

- A decision the human looked at without marking it read is not "seen", so an edit to it is not flagged. A queued draft is still flagged by the page itself.
