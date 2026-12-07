## Why

The theme card's starting theme is recorded on the watcher pass after the one that posts the card. A theme saved between the two passes (about 300 ms) becomes the starting theme, so the card never closes and the walkthrough stalls. The browser test saves a theme that quickly and fails about one run in three.

## What Changes

- The system records the saved theme in the same step that posts the theme card, so any later theme save closes it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `first-run-onboarding`: when the theme card's starting theme is recorded.

## Impact

`internal/board/onboarding.go`. No schema, API, MCP, CLI or `embed` change.
