## ADDED Requirements

### Requirement: Loopback MCP address and accurate refusals

The stdio proxy SHALL send MCP requests to the server's loopback address even when the browser domain is active. When the server refuses a request with 401, the tool error SHALL say that the running server does not accept this project's credential and SHALL name the one fix. When it refuses with 403, the tool error SHALL include the server's stated reason and SHALL say the credential was not the problem. Neither error SHALL tell the user to start a server that is running. After a 401, the proxy SHALL read the project's token file again and retry the call once when the secret changed, and SHALL register the project again and retry once when this proxy process created the refused credential. A credential that this process did not create SHALL NOT be replaced automatically.

#### Scenario: A project starts with the browser domain active

- **WHEN** the browser domain is active and a stdio client starts in a project that has never used the board
- **THEN** its first board tool call registers the project and succeeds against the loopback address

#### Scenario: The server refuses the Host header

- **WHEN** the server answers 403 with a stated reason
- **THEN** the tool error includes that reason and says the credential was not the problem

#### Scenario: The credential was rotated after the call read it

- **WHEN** another process replaces the project's token file and the server refuses the earlier secret
- **THEN** the proxy retries once with the new secret and the call succeeds

#### Scenario: The server does not accept a credential from elsewhere

- **WHEN** the server answers 401 for a credential this proxy process did not create and the file is unchanged
- **THEN** the tool error says the running server does not accept the credential and names the fix, and no new credential is registered
