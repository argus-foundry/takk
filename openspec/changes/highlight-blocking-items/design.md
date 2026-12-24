## Decisions

- A blocker is an item counted in "items left" whose `fields.blocking` is `true`. So it is open, not deferred, not sent back, not resolved, not covered by a queued closing response, not of a quiet kind and not of the host's task kind. Any custom kind that sets the field to `true` and is not quiet counts.
- The count is derived in Decide from the items it already loads. Alternative rejected: a new API count, which would duplicate the "waiting" rule on the server, which does not know the host's task kind.
- Blockers sort ahead of the other cards in their tab. Cards otherwise keep their order. When a live update changes that order, the scroll position moves so that the focused control, or else the first unchanged card on screen, stays put. A reader with nothing focused who can still see the header counts is left where they are, so the new blocker is seen instead.
- The marker is a solid warning-colour pill with an icon and a number. No animation, sound or notification.
- The board list is not reordered, and Decide's default board is unchanged.

## Known limit

In a board list long enough to scroll, a marked board can be outside the visible part of the desktop list.
