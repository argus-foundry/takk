## Decisions

- **Origin:** `localhost` with the port of the managed server record, not `takk.localhost` or the domain. The server already accepts `localhost` as a browser origin, and a session is bound to the origin that exchanged the ticket.
- **TLS:** a server configured with its own certificate keeps its own address.
- **Security:** another local process could already reach the port that the external browser uses; nothing new is exposed. Pane sessions are separate from domain sessions.
