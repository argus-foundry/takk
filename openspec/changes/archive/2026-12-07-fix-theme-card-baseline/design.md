## Context

`AdvanceOnboarding` posts the theme card in one transaction. `advanceThemeStep` filled `onboarding.theme_baseline` on the next pass. This supersedes the accepted risk in `refine-onboarding-copy-and-item-types`, which assumed nothing could save a theme within 300 ms.

## Decisions

Write `theme_baseline` in the transaction that posts the theme card. The watcher holds the settings lock across that transaction, so the recorded theme is the one in effect when the card appears.

Keep the fill-on-first-pass fallback for a theme card posted by an earlier release that has no baseline yet.

Making the test wait before saving was rejected: it hides the window and leaves the stall in the product.
