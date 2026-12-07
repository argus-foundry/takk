## Why

The Submit button promises ⌘↵, but picking an answer moves focus to a card. A folded receipt treats any Enter as "open me", including ⌘↵ and Ctrl+Enter, so the shortcut usually reopens the card and sends nothing. Focused passages and annotation cards take the key the same way.

## What changes

- Cmd+Enter and Ctrl+Enter submit while a receipt, a passage or an annotation card has focus. With Shift they submit and close.
- Enter without Cmd or Ctrl keeps its current behaviour on each of them.
- The annotation comment box keeps Cmd+Enter and Ctrl+Enter for saving the comment.

## Capabilities

### Modified capabilities

- `decide-page`: the submit shortcut.

## Impact

The Decide page script and its browser tests. No API, MCP, CLI or `embed` change.
