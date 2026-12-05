## Context

The proxy picks the address for each call. When the browser domain is active it used the domain's origin, which reaches the server through a local reverse proxy. The MCP endpoint is served by the SDK's streamable handler, which rejects a request whose Host header is not a loopback name when the connection is local. A request through the domain carries the domain as Host, so the same valid credential gets 200 on the loopback address and 403 through the domain. The proxy mapped both 401 and 403 to one "credential rejected" message.

## Decisions

- **Use loopback for MCP.** The proxy already dials 127.0.0.1 regardless of the origin it is given, so the domain origin added nothing but the Host header the endpoint refuses. Relaxing the endpoint's Host check instead would weaken a protection for a client that never needs it.
- **Keep the approved-origin check loopback-only.** Dropping the domain from the allowed origins stops a later change from reintroducing it.
- **Separate 401 from 403.** The two mean different things and need different fixes. The proxy records the typed refusal in its transport, because the SDK flattens transport errors into text.
- **Recover once.** A refusal can come from a credential rotated by another process after the call read the file, so the retry re-reads the file. Registering again is limited to credentials this process created: a credential from elsewhere may have been revoked on purpose.

## Risks

A server reachable only through the domain, with nothing on the loopback port, no longer works for MCP. The server always listens on loopback when managed, and the proxy refused non-loopback listeners before.
