## Why

Cmd+Enter / Ctrl+Enter usually did nothing on Decide, although the Submit button shows ⌘↵. Picking an option moves focus to a card, and a focused folded receipt took the Enter itself and reopened instead. Selectable text, annotation cards and highlights did the same.

## What Changes

- Cmd/Ctrl+Enter submits from any focused control on the Decide page; with Shift it submits and closes.
- Plain Enter on those controls keeps its behaviour. The annotation comment editor still uses Cmd/Ctrl+Enter to save the comment, and open dialogs still keep the shortcut from submitting.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: states where the submit shortcut applies.

## Impact

The keyboard handling in `internal/api/static/app.js` and the browser tests.
