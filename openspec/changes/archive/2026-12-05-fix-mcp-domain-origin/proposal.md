## Why

With the browser domain active, every board tool call from a project's agent session failed with "Board credential rejected, run ./start.sh or /takk:quickstart", while the plugin's band showed the board connected. The credential was valid in the board database. The proxy had switched to the domain's address for MCP, and the MCP endpoint refuses any Host header other than loopback with a 403, which the proxy reported as a rejected credential. The message also told the user to start a server that was already running, so nothing it said led to a fix.

## What changes

- The stdio proxy always talks to the server's loopback address for MCP, whether or not the browser domain is active.
- A 401 and a 403 from the server are reported separately. A 401 says the running server does not accept this project's credential and names the one fix. A 403 reports the server's reason and says the credential was not the problem. Neither tells the user to start a server that is running.
- After a 401, the proxy re-reads the project's token file once and retries when the secret changed. It registers the project again once when this proxy process created the refused credential.

## Capabilities

### New capabilities

### Modified capabilities

- `board-mcp`: loopback-only MCP address for the stdio proxy, accurate refusal messages and one recovery attempt after a rejected credential.

## Impact

Affected code: `cmd/takk/mcp.go` and `internal/mcp/proxy.go`, with tests and the release notes. No change to the REST API, the MCP server or credential storage. Hosts that embed the board are unaffected.
