## Why

A host such as Argus proxies Decide on its own origin and wants to show it inside its web app. `frame-ancestors 'none'` blocks that.

## What changes

The Decide page, and only it, may be framed by pages of its own origin. Inside a frame it offers no Submit & close, and its links never load a page that refuses framing into the frame.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: same-origin framing and behaviour inside a frame.

## Impact

`internal/api/decide.go`, `internal/api/static/` (`app.js`, `decide.html`) and the generated site demo.
