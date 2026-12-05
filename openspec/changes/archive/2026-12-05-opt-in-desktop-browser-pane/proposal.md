## Why

The desktop browser pane shipped in v0.12.3 as always on. A security review found that the model can drive that pane, so it can operate the board as the human and answer the human's own decisions. Aaron decided (board #1406) that the pane becomes a setting, off by default, and that onboarding asks about it.

## What changes

- A new owner-only setting, "Open the board in the Claude desktop app's browser pane" (`setup.desktop_pane`), off by default, stored with the other settings and shown with a warning that Claude can operate the board as the human in that pane.
- No MCP tool and no agent-reachable route can change it.
- The CLI's `open --print --pane` prints a review link only while the setting is on, and fails with no output otherwise. The plugin uses it to gate the pane; a failed read means off and the browser server is never touched.
- First-run onboarding gets a card after the wake card that explains the risk and recommends leaving it off.
- The embedded Settings page does not show the option.

## Capabilities

### New capabilities

### Modified capabilities

- `answer-delivery`: the pane opens only when the setting is on.
- `first-run-onboarding`: a desktop pane card follows the wake card.
- `web-settings`: the option, its owner-only guarantee, and its absence from embedded Settings.

## Impact

`internal/config`, `internal/board` onboarding, `cmd/takk/open.go`, `plugin/hooks`, tests, README, `docs/` and `RELEASE.md`. The plugin manifest version is bumped. Release v0.14.0.
