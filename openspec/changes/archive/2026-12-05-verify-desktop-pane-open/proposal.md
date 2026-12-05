## Why

Live testing of the opt-in desktop pane (v0.14.0) showed that `preview_start` returns success while the pane stays hidden, that each click opens another tab, and that Decide can load unstyled and stuck on its loading screen in the pane, leaving the one-use ticket in the tab's address bar. The toast still claimed success.

## What changes

- The pane path no longer trusts `preview_start`. It verifies the tab, reuses an open Decide tab, and falls back to the external browser, closing the tab, when the ticket is not consumed and the page is not drawn within about ten seconds.
- The success message tells the person to press Cmd+Shift+B to show the pane.
- The band link reads "view takk board".
- The cause of the broken load is not fixed here. It still needs a live probe with the desktop browser tools.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the pane open is verified and falls back instead of claiming success.

## Impact

`plugin/hooks`, plugin tests, README, docs and `RELEASE.md`. The plugin manifest version is bumped. Release v0.14.1.
