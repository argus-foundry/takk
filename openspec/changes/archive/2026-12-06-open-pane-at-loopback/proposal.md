## Why

The pane blocks every subresource of the takk.board page (`ERR_BLOCKED_BY_CLIENT`), so Decide shows unstyled and its script never runs; the same server at `http://localhost:<port>` loads fully in the pane.

## What changes

- `takk open --print --pane` mints its link at the server's loopback address (`localhost` plus the real port, not hard-coded) instead of the domain. The external browser keeps the preferred origin.
- The tab list's `browserOpen: false` marks the pane not open.

## Capabilities

### Modified capabilities

- `answer-delivery`: the pane link origin and structured visibility.

## Impact

`cmd/takk`, plugin, tests, docs, `RELEASE.md`, plugin manifest 0.3.7. Release v0.14.7. Security: the pane link reaches the same local server the external browser already uses; the ticket is still one-use for 90 seconds, and the session is bound to the loopback origin, so it does not carry over to the domain.
