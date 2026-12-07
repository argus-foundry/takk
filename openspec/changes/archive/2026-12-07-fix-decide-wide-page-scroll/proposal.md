## Why

On an iPhone Duo in landscape, Decide shows its wide layout, where the whole document scrolls. The header scrolled away, the board sidebar moved up and the action bar ended up about three-quarters down the screen with card text visible beneath it. Portrait, which keeps the page one screen tall and scrolls inside it, was unaffected.

## What changes

The wide layout works like the narrow one. The page is exactly one screen tall at every width, the header and action bar stay put, and the cards, board sidebar and annotation panel each scroll on their own. The document never scrolls. Scroll keys pressed with nothing focused still move the cards, and printing still prints the whole board. Safe-area insets are padded into the header and action bar.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: the page is one screen tall at every width, with scrolling inside its columns.

## Impact

`internal/api/static/style.css` and `app.js`. No API, MCP, CLI or `embed` change.
