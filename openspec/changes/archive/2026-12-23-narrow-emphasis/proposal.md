## Why

Pairing emphasis markers the way GitHub does ate characters from code-like text, such as `count(*)` and `__DEV__`, and each repair broke another case.

## What changes

- Bold and `~~` strikethrough match as they did in 1.13.1.
- Italics and single-tilde strikethrough have one narrow form.
- `__bold__` and other nesting are not rendered.

## Capabilities

### Modified capabilities

- `decide-page`: Inline Markdown formatting.

## Impact

`markup.js`, its Go mirror and the `board-usage` skill. No API change.
