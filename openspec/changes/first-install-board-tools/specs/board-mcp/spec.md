## ADDED Requirements

### Requirement: Stdio replies survive end of input

When standard input ends, the `mcp` subcommand SHALL write the reply to every request it has already read before it exits, waiting at most five seconds for replies still being prepared.

#### Scenario: A single piped request

- **WHEN** a client writes one `initialize` request and closes standard input
- **THEN** the reply is written to standard output and the process exits successfully.
