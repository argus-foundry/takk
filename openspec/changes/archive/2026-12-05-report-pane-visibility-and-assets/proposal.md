## Why

Aaron revealed the pane and saw two Decide tabs with the ticket still in the address bar and an unstyled page: the pane opens, but the page's assets and script do not load there. Separately, no tool can show the pane, so "opened" can be reported while nothing is on screen.

## What changes

- When the tab list says the pane is hidden or not open, the reply no longer claims success: it says the pane is hidden, gives the Cmd+Shift+B hint, and also opens the external browser. The sentence the browser ended its tab list with is logged.
- When the page does not load, the mod logs each request's path and status and the first console lines (links reduced to paths) before closing the tab, so the cause of the missing assets is named.

## Capabilities

### Modified capabilities

- `answer-delivery`: honest pane visibility and a page-load report.

## Impact

`plugin/hooks`, tests, `RELEASE.md`, plugin manifest 0.3.6. Release v0.14.6.
