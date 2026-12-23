## Why

The local file viewer's header takes about 40% of a small preview with the file name, full path and a row of buttons, so the content reads as secondary. Markdown headings also show their literal `#` markers.

## What Changes

- The preview shows content first under one slim row: file name, a "..." details menu and a close button.
- Path, size, type, Copy path, Open in new tab, line wrapping and image zoom move into the menu.
- Markdown previews render headings. Board item text is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: local file preview layout and Markdown headings in previews.

## Impact

`local-paths.js`, `local-paths.css`, `markup.js`, `app.js` and the generated site demo. The `LocalPaths` API is unchanged.
