## Why

After an author edits out accidentally posted sensitive text, the previous version remains readable in Decide and through the comparison API. A response receipt or inbox notice created before the edit can also retain a copy.

## What changes

- Let the item author use `redact_previous` on MCP `board_update` and REST item PATCH to remove the stored comparison, either in the same update that removes sensitive content or after the edit has already been made.
- Let an authorized human redact an existing comparison from the item's controls in Decide, including on closed items. Show “Previous version redacted” where the comparison would have appeared.
- Remove the comparison's stored content and clear older copies of authored text in receipts, inbox summaries, historical answer labels and Decide's cached comparisons and annotation excerpts. Preserve response outcomes and separately written feedback.
- Publish a content-free invalidation so other Decide sessions discard the redacted comparison.

## Capabilities

### New capabilities

### Modified capabilities

- `board-items` defines authorization, revision checks, redacted history and atomic removal of stored copies.
- `board-api` exposes redaction through item PATCH and reports redacted comparison and receipt state.
- `board-mcp` adds the same author operation to `board_update`.
- `decide-page` adds the human action and clears redacted content from comparison and draft views.
- `answer-delivery` preserves event cursors and receipt references while redacting authored text in pending summaries.

## Impact

- The shared Go board service and SQLite records, REST and MCP contracts, and Decide item and history views.
- Existing item comparisons and feedback records are eligible for redaction. The operation covers copies managed by the board service and supported Decide sessions. Backups, exported or copied text, and independently written feedback are outside its scope.
