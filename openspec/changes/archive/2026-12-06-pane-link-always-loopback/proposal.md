## Why

After v0.14.7 Aaron's pane still opened at the domain. The likely cause is a takk CLI that predates v0.14.7 (it ignores the pane's need for a loopback address), and the loopback rule also kept a TLS server's own address.

## What changes

- `open --print --pane` always uses `localhost` and the server's real port, whatever domain, proxy or certificate is configured (a certificate keeps https at the loopback name).
- The plugin refuses a pane link that is not at a loopback host, before touching the browser, and says the CLI is older than the plugin and to update takk.

## Capabilities

### Modified capabilities

- `answer-delivery`: always-loopback pane link and the plugin's check.

## Impact

`cmd/takk`, plugin, tests, `RELEASE.md`, plugin manifest 0.3.8. Release v0.14.9.
