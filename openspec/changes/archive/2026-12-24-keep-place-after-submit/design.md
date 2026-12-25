## Context

`submit()` ends by rendering and scrolling the board to the top, and `renderSubmitNotice` puts the result in the page flow above the cards. Answered cards leave the list, so restoring the old scroll offset alone would still move the page.

## Decisions

- **Anchor to a card, not an offset.** Each render made by Submit measures the active card's top before it and corrects the scroll after it. Submit renders twice (busy, then result), and the person may scroll during the round trip, so each render is measured on its own. The browser's clamping gives "closest possible" for a short list.
- **Closed active card.** The anchor becomes the next unanswered card in the order before the render, else the nearest before. It is held where it was, then moved only as far as needed to sit between the toolbar and the queue bar.
- **Toast outside the flow.** A fixed element at the end of the page, so showing and removing it reflows nothing. It sits above the queue bar (which already holds the safe area). When that spot would cover one of the active card's controls it sits over the header instead, which hides header controls until it goes, but never the card or the queue bar.
- **Announcements.** A persistent, visually hidden status region carries the text; the visible toast has no live role, so its buttons are not read out.
- **Lifetime.** Success times out after 6 seconds, pauses while hovered or focused, and still disappears on navigation or edits. A failure has no timer and survives navigation and edits, since the item may be on another board. It goes when dismissed, replaced, or when nothing it points to needs another look.
- **Refresh errors** move from the in-flow status line to the toast.

## Non-goals

Other messages in the status line (archive, restore, copy and annotation errors) stay where they are. Switching boards or tabs still starts at the top.
