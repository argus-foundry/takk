## MODIFIED Requirements

### Requirement: Update command

The CLI SHALL provide `update`, which looks up the latest GitHub release and, when it is newer than the running binary, downloads the binary for the platform, verifies its checksum and version, replaces itself and restarts a running server under the all-or-nothing rule. After installing a release it SHALL say which release it replaced with which, and that it restarted the server only if the server now runs the new release; it SHALL NOT say it is up to date. When the binary is already current and a running server is older, it SHALL restart that server and say so. It SHALL say it is up to date only when it changed nothing. For a checkout's binary it SHALL change nothing and print the checkout update steps. For a local build without a release version it SHALL change nothing and say so. `--check` SHALL only report. When the installed Claude Code plugin is older than the latest release, `update` SHALL print `claude plugin update <plugin>` and say to run `/reload-plugins` in Claude Code; without Claude Code or the plugin it SHALL say nothing about it.

#### Scenario: Newer release

- **WHEN** a 1.4.0 binary runs `update` and 1.5.0 is the latest release
- **THEN** it installs 1.5.0, restarts the running server and ends by saying it updated 1.4.0 to 1.5.0 and restarted the server.

#### Scenario: Newer release with the server stopped

- **WHEN** the same update runs while no server is running
- **THEN** it reports the update from 1.4.0 to 1.5.0, says nothing about a restart and leaves the server stopped.

#### Scenario: Nothing to do

- **WHEN** the binary and any running server are on the latest release
- **THEN** `update` says it is up to date, and so does `update --check`.

#### Scenario: Only the server is old

- **WHEN** the binary is on the latest release and the running server is older
- **THEN** `update` restarts it, says so and does not say it is up to date.

#### Scenario: Plugin behind

- **WHEN** the installed plugin is older than the latest release
- **THEN** `update` prints the plugin update command and says to run `/reload-plugins`.

#### Scenario: Checkout

- **WHEN** `update` runs from a checkout's binary
- **THEN** it prints the pull, rebuild and restart commands and replaces nothing.

#### Scenario: Offline

- **WHEN** the release cannot be looked up
- **THEN** `update` fails with one message and changes nothing.
