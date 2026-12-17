## Why

Aaron reviewed the shipped change highlighting and settled four open questions. An edit to an item nobody had read yet should not show a Changed badge or a comparison. A decision reopened on an archived board must reach the human. The badge belongs on cards only. A disabled Submit button should say why it is disabled.

## What changes

- Flag an edit, and show its comparison in Decide, only when the human had seen the item before the edit: they had read it, had not yet acknowledged an earlier edit, or had answered the decision being reopened.
- Reopening an answered decision on an archived board unarchives the board, the way a new post does.
- State that the Changed badge and comparison appear on item cards, not on task rows.
- A disabled Submit button explains in its tooltip why it cannot be used.

## Capabilities

### New capabilities

### Modified capabilities

- `board-items` narrows when an edit is flagged and unarchives a board on reopen.
- `board-api` exposes whether the latest edit came after the human had seen the item.
- `decide-page` shows comparisons only for seen items, limits them to cards, and explains a disabled Submit.

## Impact

- `internal/board` (update, archive reasons), `internal/api/static/app.js`, the API README and Decide guide, and their tests.
- No schema change. Items edited before this change keep their stored indicators.
