## Why

Card text was readable through and between the tabs while the tab bar was stuck over scrolled content.

## What changes

The stuck tab bar has a solid backdrop across the whole cards column, keeping its faded lower edge.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: the stuck tab bar hides the cards beneath it.

## Impact

`internal/api/static/style.css` and the Aurora toolbar colour in `internal/theme/palettes.css`.
