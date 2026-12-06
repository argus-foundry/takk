## Why

Aaron's desktop Claude found the pane loads Decide's assets from `takk.test` but blocks `takk.board`, so the pane seems to allow only local hosts: `localhost`, `127.0.0.1`, `*.localhost` and `*.test`. The plugin's check allowed only the three loopback names and logged nothing about the host.

## What changes

- The plugin's pane check allows `*.localhost` and `*.test` as well as loopback, and logs the refused host name (never the path or ticket).

## Capabilities

### Modified capabilities

- `answer-delivery`: the pane host allowlist and its log line.

## Impact

Plugin, tests, `RELEASE.md`, manifest 0.3.9. Release v0.14.10. The CLI already always mints the pane link at `localhost` (v0.14.9).
