## Why

A table in an item body renders as one run-on paragraph of pipes. Zooming a tall image in the file viewer sizes it to twice the modal in both directions, leaving an empty gutter, a cut-off edge and sideways scrolling.

## What Changes

- Item bodies and Markdown previews render pipe tables, fenced code, headings, block quotes, horizontal rules, task-list checkboxes, strikethrough and `*`/`+` bullets. Numbered lists keep their first number.
- The server's rendered-text projection for annotation anchors follows the same rules, including Markdown links, which it did not strip before.
- Zoom makes the image exactly as wide as the modal content and scrolls vertically. Its control moves from the "..." menu to the slim bar and appears only when zoom would change something.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: Markdown block rendering, annotation projection and image zoom.

## Impact

`markup.js`, `app.js`, `style.css`, `local-paths.js`, `local-paths.css`, `internal/board/annotations.go` and the generated site demo. The `LocalPaths` API is unchanged.
