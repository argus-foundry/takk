## Why

In a fresh session the band showed the yellow "⚠ offline" badge before the plugin had its first answer from the board, which looks like a fault when the board is only starting. Separately, when the desktop pane fell back to the external browser, the person was not told why.

## What changes

- The band shows a dimmed "connecting…" in place of the counts until the first board check answers. It shows offline only after the first check and one retry both fail, or after any failure once a check has answered. The view takk board link stays available while connecting.
- When the pane was turned on but fell back, the toast says so with a short non-secret reason, and the reason is logged. A pane that is off falls back without comment.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the connecting state, and the pane fallback reason.

## Impact

`plugin/hooks`, plugin types, plugin tests, docs and `RELEASE.md`. The plugin manifest version is bumped. Release v0.14.2.
