## Why

WebKit can reject access to IndexedDB or reject draft image writes. Decide currently stops before uploading the screenshot when that happens.

## What changes

- Keep draft images usable in the current page when browser storage fails.
- Cover storage failures in the Chromium and WebKit screenshot paste tests.

## Capabilities

### New capabilities

### Modified capabilities

- `decide-page` allows best-effort reload recovery for image drafts.

## Impact

The Decide composer and browser tests change. Existing draft images remain readable.
