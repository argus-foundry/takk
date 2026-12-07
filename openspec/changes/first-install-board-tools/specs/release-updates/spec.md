## MODIFIED Requirements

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
