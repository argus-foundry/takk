## Why

Aaron's recording of Decide showed two rough spots: the "Show empty boards" switch sat directly under a short board list instead of at the bottom of the rail, and the Queued responses page did not say what queued means.

## What changes

- The rail is a column and its footer (Archived boards and the empty-boards switch) is pinned to the bottom edge of the rail.
- A short description sits under the Queued responses heading.

## Capabilities

### Modified capabilities

- `decide-page`: rail footer placement and the queued page description.

## Impact

`internal/api/static`, e2e checks, `RELEASE.md`. Release v0.14.8 (the plugin is unchanged).
