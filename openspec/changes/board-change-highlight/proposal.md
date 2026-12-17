## Why

When an item becomes unread after an edit, the human has to reread it to find what changed. A decision edit can also change the meaning of a choice the human has already selected or submitted.

## What changes

- Accept an optional `change_note` via `board_update` and the REST item PATCH so authors can say what changed and why.
- Retain the previous authored version for each item's latest reviewable edit. In Decide, show a Changed badge, any note, and a field, body, and option comparison for unread edits. Keep the previous version available after acknowledgment.
- Preserve draft feedback and require the human to review the edited question before submitting a queued answer. The proposed policy for submitted answers is an explicit reopen that preserves the old answer as history and marks it stale. Aaron's decision on that policy is pending.

## Capabilities

### New capabilities

### Modified capabilities

- `board-items` adds authored change records and the proposed lifecycle for revising an answered decision.
- `board-api` adds optional update input and scoped access to the latest comparison.
- `board-mcp` adds the same update input and guidance for authors.
- `decide-page` shows edits, previous versions, and answer status in the review flow.

## Impact

- Board service, SQLite item storage, REST item resources, MCP update schema, and browser review views.
- Existing update calls continue to work with their current input. Historical items begin with no authored comparison.
