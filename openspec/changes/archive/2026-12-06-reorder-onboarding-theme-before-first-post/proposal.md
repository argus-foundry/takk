## Why

Aaron reviewed the 1.1 onboarding listing and asked for five changes: a one-line address card body, a tidier Sexy domain summary, a clearer second wake option, and the theme card ahead of the first-post card.

## What changes

- The address card body is "Choose the URL for your board." It drops the current-default sentence and the IANA root-zone note.
- The Sexy domain summary reads "https://takk.board — requires setting up puma-dev, which takes a few minutes, but makes the board easy to find in your browser."
- The wake card's second option is "Wait until I next chat with the agent", and its summary says only that the agent stays idle until you send it a message.
- The walkthrough now ends: pane, login service if offered, try a theme, first post, then the "You're set up" FYI. The first-post card appears only after the theme card closes. If an agent already posted by then, the first-post card is skipped.

## Impact

No wire change. A board already waiting on the first-post card at upgrade still completes when an agent posts.
