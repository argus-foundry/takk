## Why

In a narrow desktop pane the tab bar covered the top of the card after it: the sent confirmation lost its top border and padding, and the empty-state card lost its first line.

## What changes

- At narrow widths the toolbar is positioned in the page flow, but kept the sticky offset from wider layouts (`top` equal to the header height), so it was drawn that far below its place. The narrow rule now resets `top`.
- e2e checks that content after the tab bar starts at or below its bottom edge at 500, 600, 700 and 850 pixels, on every tab, at rest and scrolled, and for the sent confirmation.

## Capabilities

### Modified capabilities

- `decide-page`: narrow-width toolbar placement.

## Impact

`internal/api/static/style.css`, e2e, `RELEASE.md`. Release v0.14.11; the plugin is unchanged.
