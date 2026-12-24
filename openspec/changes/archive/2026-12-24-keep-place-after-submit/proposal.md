## Why

A person working through a board skips an item and answers later ones. On Submit, Decide jumps to the top to show "Answers sent", and they have to scroll back to the item they were on.

## What changes

- Submit keeps the active card focused, active and at the same place on screen, even when answered cards around it disappear. If the active card itself closed, the next unanswered card takes over with the smallest scroll.
- "Answers sent" and submit failures move from the top of the page to a floating toast that shifts nothing.
- A failure toast stays until the person acts and has a control that goes to the first item needing another look.
- Submit & close and its confirmation page do not change.

## Capabilities

### Modified capabilities

- `decide-page`: Where the submit result shows and what Submit does to the reader's place.

## Impact

`decide.html`, `app.js`, `style.css`, the site demo copy and the browser checks. No API or database change.
