## Context

Wide Decide relied on document scrolling with sticky header, sidebar and action bar. On the reported device those sticky elements ended up out of place. The 850px-and-below layout, which does not scroll the document, was fine on the same device.

## Decisions

- Use the fixed-height column at every width rather than only on touch devices, so there is one scrolling model to test.
- Height is `100dvh`, with `100svh` and `100vh` as fallbacks.
- With a non-scrolling document, browsers do not send scroll keys pressed on the body to an inner column, so the page forwards them to the cards.

## Risks

The device symptom was not reproduced: Chromium and WebKit keep sticky elements in place in emulation. The tests assert the property that removes the cause (the document never scrolls); confirmation needs the device.
