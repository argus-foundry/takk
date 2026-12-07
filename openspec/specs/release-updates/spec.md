# release-updates Specification

## Purpose
How a standalone install learns about a newer release and updates itself: the binary following the plugin, the update command, the daily release check and the notice.
## Requirements
### Requirement: The managed binary follows the plugin

When the plugin launches MCP and the plugin-managed binary is the CLI in use and reports an older release than the plugin's version, the launcher SHALL run the existing binary for that session without waiting and SHALL, in the background, install the plugin's release by the same checksum-verified download and `go install` fallback as quickstart, then restart a running server that is on an older release. It SHALL NOT download when the managed binary is at the plugin's version or newer, when the recorded CLI is another binary, when no managed binary exists, or when the plugin is disabled for the session. The one exception for a missing managed binary is the first install described in `easy-quickstart`, when no CLI exists at all.

#### Scenario: Plugin updated

- **WHEN** the plugin is 1.4.0, the managed binary is 1.3.0, and the plugin launches MCP
- **THEN** MCP starts at once, the managed binary becomes 1.4.0, and a running 1.3.0 server is restarted on it without rerunning quickstart.

#### Scenario: Binary ahead of the plugin

- **WHEN** the managed binary is newer than the plugin
- **THEN** the launcher downloads nothing and runs it.

#### Scenario: Someone else's CLI

- **WHEN** the recorded CLI is a checkout's binary
- **THEN** the launcher downloads nothing and runs that binary.

### Requirement: A failed release is not retried at once

After an upgrade of an installed binary failed, MCP launches SHALL NOT try that release again for an hour, and a failure to replace the binary SHALL NOT be retried by building the same release another way. A managed binary that cannot report its version SHALL be replaced. A failed first install, with no CLI at all, is tried again by the next launch.

#### Scenario: Broken release

- **WHEN** the new server does not start and another session launches MCP a minute later
- **THEN** that session uses the old binary and nothing is downloaded or restarted.

### Requirement: An update is all or nothing

Replacing the managed binary and restarting its server SHALL end with either the new binary installed and, if a server was running, a healthy server reporting the new version, or the previous binary restored and, if a server was running, the previous server running again. A failed or interrupted download SHALL leave the existing binary untouched. A failed update SHALL record one line naming the release and the reason, which a successful update removes. A server that is stopped SHALL stay stopped.

#### Scenario: Download fails

- **WHEN** the release cannot be downloaded or built
- **THEN** the old binary keeps serving, one error naming the release is recorded and shown in the band, and no temporary file remains.

#### Scenario: New server does not start

- **WHEN** the new binary is installed but its server does not become healthy
- **THEN** the previous binary is restored, its server is started again, and the error is recorded.

#### Scenario: Interrupted update

- **WHEN** an update stopped after replacing the binary and before the server was restarted
- **THEN** the next MCP launch finishes it.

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

### Requirement: Daily release check

While `update_check` is on (the default), the standalone server SHALL look up the latest GitHub release at most once in 24 hours, caching the answer and the attempt time in the data directory. The request SHALL carry nothing about the user, the machine or the board. A failed lookup SHALL produce no log line, error or notice. With the setting off the server SHALL make no request and show no release notice. Embedding hosts SHALL NOT check.

#### Scenario: Restarts within a day

- **WHEN** the server restarts an hour after a check
- **THEN** it uses the cached answer and makes no request.

#### Scenario: Offline

- **WHEN** the lookup fails
- **THEN** nothing is logged or shown, and the next attempt is at least 24 hours later.

#### Scenario: Turned off

- **WHEN** the owner turns `update_check` off in Settings
- **THEN** no request is made and Decide and the band show no release notice.

### Requirement: Update notice

When a newer release than the running server is known, `GET /api/v1/release` SHALL report the current version, the latest version and the one command to run, to an agent credential or a browser session, and Decide and the Claude Code band SHALL show a short notice with the version and that command. When an update has failed they SHALL show that instead. With nothing to report they SHALL show nothing. The notice SHALL NOT block, cover or reorder board content. The Decide notice SHALL be dismissible for that version in that browser.

#### Scenario: Newer release in Decide

- **WHEN** the server is 1.4.0, 1.5.0 is cached, and the owner opens Decide
- **THEN** a one-line notice names 1.5.0 and the update command, and can be dismissed.

#### Scenario: Newer release in the band

- **WHEN** the same server answers the band's poll
- **THEN** the band names 1.5.0 and the update command.

#### Scenario: Up to date

- **WHEN** no newer release is known
- **THEN** neither surface shows anything extra.

