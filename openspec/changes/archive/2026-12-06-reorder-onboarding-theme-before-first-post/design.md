## Decisions

- **Sequential, not parallel.** The theme card and the first-post card are never open together. The step machine tracks one open card, and two cards would ask for two things at once. The theme card closes when the theme changes or the human marks it done, and then the first-post card appears.
- **Early posts.** An agent can post while the theme card is open. When the theme card closes, the service checks for any item on a board other than Getting started and the demo. If one exists it posts the "You're set up" FYI directly, so the first-post card never waits for a post that already happened.
- **Archive.** Archiving is unchanged: step complete and no open items.
