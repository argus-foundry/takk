## Why

Aaron's live test of v0.14.3 found the new tab, then fell back with "the tab was closed", and the fallback line appeared twice for one click.

## What changes

- The verify step now needs three consecutive tab listings without the tab before it says closed, and follows the tab by address if the pane renumbers it.
- A second press of the open while one is running is ignored.
- A fallback after the tab was closed or the page did not load logs the same masked diagnostics (tab-list shape, the id format looked for, the id formats seen).

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the tolerant tab check, single flight, and fallback diagnostics.

## Impact

`plugin/hooks`, plugin tests, `RELEASE.md`, plugin manifest 0.3.4. Release v0.14.4.
