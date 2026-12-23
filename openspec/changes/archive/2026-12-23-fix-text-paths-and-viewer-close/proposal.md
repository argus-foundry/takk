## Why

Agents usually write file paths in backticks, and Decide leaves those unclickable. On a short file preview with the details menu open, the first press on Close only shrinks the dialog. A bare link followed by a very long run of `)` freezes the page.

## What Changes

- With a local file endpoint, an inline code span that is exactly one local path gets the same path link, View and Copy path controls as a plain path, inside the code span.
- One press on Close closes the file viewer while its menu is open.
- Trimming punctuation and unbalanced brackets from a bare link takes linear time, with unchanged results.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: paths in inline code, viewer close and long link trimming.

## Impact

`markup.js`, `local-paths.js` and the generated site demo. Rendered text and annotation anchors are unchanged.
