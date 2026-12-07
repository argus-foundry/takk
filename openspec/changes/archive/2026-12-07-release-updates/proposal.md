## Why

Standalone users do not learn that a new release exists, and updating takes several manual steps. After `claude plugin update`, the plugin is new but the server keeps running the old binary until the user reruns quickstart, stops the server and runs quickstart again.

## What Changes

- **The binary follows the plugin.** When the plugin's MCP launcher finds a managed binary older than the plugin, it installs the matching release in the background and restarts the running service. A failure keeps the old binary serving and records one clear error. This replaces the rule that only quickstart downloads.
- **`update` command.** Checks the latest GitHub release, downloads and verifies the binary, restarts the service, and names the plugin commands to run when the plugin is behind. A checkout is told the checkout steps.
- **Update notice.** The standalone server checks GitHub releases at most once a day, caches the result in the data directory, and Decide and the Claude Code band show the newer version with the one command to run. A new `update_check` setting (default on) turns the check off.
- Quickstart now restarts an older running service when it upgrades, and never downgrades a newer binary.

## Capabilities

### New Capabilities

- `release-updates`: how a standalone installation learns about a new release and moves to it.

### Modified Capabilities

- `easy-quickstart`: the plugin-managed CLI install now follows the plugin's version from the MCP launcher too.

## Impact

- `plugin/scripts/board-cli.sh`, `plugin/hooks/`, plugin version 1.4.0.
- New `internal/release` package; new CLI commands `update` and the internal `apply-update`.
- New standalone-only REST resource `GET /api/v1/release`. Embedding hosts do not mount it and never check for releases.
- Outbound network: one unauthenticated request a day to the GitHub releases API, and release asset downloads during an update.
