## Why

The "Show empty boards" row was translucent and floated above the bottom of the sidebar, so board rows scrolled through its text and showed below it.

## What changes

The board list scrolls in its own area, and the footer holding the switch and Archived boards sits below it, opaque, at the bottom edge of the desktop rail and the phone drawer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: the rail footer stays at the bottom edge and board rows never pass beneath it.

## Impact

`internal/api/static/` (`app.js`, `decide.html`, `style.css`) and the generated site demo.
