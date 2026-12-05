## Why

Aaron's live v0.14.4 diagnostics showed the tab list was readable JSON but the mod parsed zero tabs: each tab names its address under a key other than `url` (the masked line points to `tabUrl`), and the mod dropped any tab with no `url` key. That is why the new tab was never found and an open Decide tab was never reused.

## What changes

- A tab is any object that names a tab id; its address is read from any URL-like key (`url`, `tabUrl`, `pageUrl`…), else any link-valued field, else empty.
- Tab lists are parsed from JSON text even with a line before or after it, and the text fallback reads each `tabId` chunk.
- Diagnostics keep the server's field names and mask only values, with more lines.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the tab-list reader.

## Impact

`plugin/hooks/pane.ts`, tests, `RELEASE.md`, plugin manifest 0.3.5. Release v0.14.5.
