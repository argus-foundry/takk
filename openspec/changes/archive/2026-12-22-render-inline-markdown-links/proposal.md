## Why

Decide shows Markdown link syntax literally and autolinks the destination. Reviewers should see a short, readable label that opens the intended page.

## What changes

- Render inline Markdown links wherever Decide formats board item text.
- Allow HTTP, HTTPS and mailto destinations. Preserve inline code, bare HTTP(S) links and literal text for unsupported destinations.

## Capabilities

### New capabilities

### Modified capabilities

- `decide-page` gains labeled inline links in formatted item text.

## Impact

The standalone and embedded Decide pages share the affected browser renderer.
