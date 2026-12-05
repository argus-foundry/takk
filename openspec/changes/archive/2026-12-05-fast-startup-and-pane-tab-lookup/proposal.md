## Why

Aaron's live test of v0.14.2 showed two problems: the pane failed with "the new tab could not be found", and the band took about 30 seconds to reach connected at startup.

## What changes

- The pane finds the new tab for any id spelling (not only numbers), retries the tab list for about 1.5 seconds, and also matches a Decide tab by its address. If it still finds nothing, it logs the masked structure of the browser's replies so the real shape can be matched.
- Startup retries about once a second until the board first answers, instead of backing off 5, 10 and 20 seconds. Connecting shows for ten seconds of failures before offline. A start slower than five seconds logs how long it took, how many checks and the last failure.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the startup retry and grace period, and the pane tab lookup.

## Impact

`plugin/hooks`, plugin tests, docs and `RELEASE.md`. The plugin manifest version is bumped. Release v0.14.3.
