## Decisions

- The three focused-element Enter handlers ignore the key when Cmd or Ctrl is held, so it reaches the one document handler that already submits. Moving submit to a capture listener was rejected: it would also have to repeat the dialog, composer and animation guards.
- Open dialogs and drawers, and the short completion animation after an answer, keep ignoring the shortcut as before.
