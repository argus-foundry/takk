## Context

- REST PATCH in `internal/api/resources.go` and MCP `board_update` in `internal/mcp/items.go` both pass `board.UpdateInput` to `Service.Update`. The service checks edit access, the expected revision, and field validity before persisting. Integration re-kinds are restricted to initial-state items. Integration-only field updates keep the authored revision.
- `internal/store/sqlite.go` stores the current item payload. Update events identify the item, revision and operation without recording the old content. `internal/board/history.go` pages through closed items, and response receipts retain snapshots for accepted responses. Neither records general authored version history.
- The decision preset in `internal/board/kinds.go` moves a submitted answer from open to terminal. `internal/board/responses.go` saves the answer, receipt and delivery notice, and `Service.Update` rejects terminal items. An answer selected in Decide is a local draft until Submit. The browser already flags changed drafts after snapshot reconciliation and uses a revision-checked attention endpoint for read state.

## Goals / Non-goals

- Let the human see what changed and, when supplied, why the author made the edit.
- Preserve the distinction between a local draft, an answer submitted to a previous version, and a response to the current version.
- Limit the first release to the latest authored comparison and the existing response history.

## Decisions

### Compare the latest authored edit

Capture the before and after values of kind, subject, body and typed authored fields in one bounded change record per item. Build that record in the shared update transaction after validation and before overwriting the current item. Retain both sides so a later operation outside authored updates cannot be misattributed to the edit. Several edits before acknowledgment show the immediately preceding version against the latest authored edit. Keep the revision on each side so the comparison has a clear scope.

Include material changes made through the normal update path. Exclude `trigger_pending`-only edits for action and todo, integration-only updates, force refreshes without reviewable content changes, and attention and response operations. A kind migration uses its existing path and leaves the comparison tied to the earlier edit.

### Keep the update note optional

Accept `change_note` as plain text and trim surrounding whitespace. An empty or omitted note means the new change record has no note. Set a 480-byte limit after trimming, consistent with the API's use of byte limits for authored text. A note by itself leaves the item and previous change record intact. Instruct MCP callers to explain what changed and why when editing an item the human is reviewing, especially a decision.

### Give the browser a durable comparison

Add lightweight change availability and unread-change status to authorized item snapshots for Decide. Fetch the comparison and prior version on demand through an item-scoped REST resource with the same visibility checks as item reads. Keep change details out of board event and list payloads. Bind the displayed comparison to its authored revision and discard stale comparison responses on refresh.

Show a concise field summary, a line comparison for the body, and option additions, removals, edits and order changes keyed by option ID. Include recommendation and answer-note rule changes. Use accessible text labels for additions and removals, render the comparison as text, and keep the current body and its annotation targets intact. Revision-checked Mark read dismisses the prominent comparison for open cards. A compact Previous version control remains available on open cards and in closed item history. A read acknowledgment or a refresh without content changes leaves the stored comparison intact.

### Preserve the meaning of submitted answers

The draft deltas use an explicit `reopen_answered` update flag as the working proposal. Require a material edit and the existing update permission on a built-in decision whose terminal outcome came from a human answer. Keep the same item, board and pinned kind version, restore the initial state, and return the decision to the unread queue in the same transaction. Exclude first-run setup decisions because their answers can apply settings. Other terminal items retain the closed-item guard.

Carry a prior-answer summary independently of the latest comparison so subsequent edits can still display the historical choice or text answer even if its option was removed. Capture the old option label before editing. Use the existing receipt as the durable record, including its original revision and delivery history, and clear the active resolution fields on reopening. A fresh answer uses the current revision and a new action ID and follows normal delivery. Retrying the old action ID replays its original receipt without changing the reopened item. Keep the stale-answer callout visible until the decision is answered again or otherwise closed. Reopening creates the usual update invalidation.

### Tie draft answers to the reviewed version

Preserve typed notes and recoverable annotations through live refresh and reload. Require the human to review and reconfirm a previously queued choice, or replace it if the option was removed. Save the reviewed revision with the draft and retain existing in-flight submission recovery. Show a separate label for a changed draft so the UI never implies an answer was submitted when it was only queued locally.

## Risks / Trade-offs

- Several quick edits may hide an earlier difference from the default comparison. Label it “Latest edit” and preserve response receipts independently.
- A previously delivered answer may already have prompted work. Reopening makes the prior answer stale for the board and leaves the original receipt and delivery intact. Requiring an explicit flag makes reopening a deliberate action.
- Update, comparison persistence and reopening must commit together. Use the existing revision checks and transaction so a failed or racing edit cannot attach a comparison or acknowledge a newer change.

## Migration plan

Add optional change and prior-answer data with empty defaults for existing items. An answered legacy decision can acquire a comparison on its first eligible edit after upgrade. Verify upgrade and rollback behavior before release so older service versions can still read board items. Preserve existing response receipts through either version.

## Open questions

**The decision** — When an author revises a decision after you submit an answer, what should happen to that answer and the decision?

**Your options**

- Keep the decision closed and show the edit and original answer in history.
- Let the author explicitly reopen the decision and show the original answer as stale until you respond again.
- Automatically reopen every eligible edited decision and show the original answer as stale.

**Tradeoffs**

- Keeping it closed avoids adding to your queue, but the edit is easier to miss and a new answer requires a follow-up decision.
- Explicit reopening brings the revised question back to your queue and preserves what you answered, but the author has to ask for another review.
- Automatic reopening brings every eligible edit to your queue, but even minor wording changes can ask you to answer again.

**My recommendation** — Use explicit reopening and keep the previous answer visible as stale. This makes another review deliberate and keeps a record of what you answered.
