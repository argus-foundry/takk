## Why

Takk keeps its board data in the operating system's user configuration folder, `~/Library/Application Support/takk` on macOS and `~/.config/takk` on Linux, while v1.2.0 put the plugin's binary in `~/.takk`. The owner wants everything Takk keeps for a user in the one folder it owns.

## What changes

- The default data directory becomes `~/.<product>/data` on every platform. `TAKK_DATA_DIR`, `--data-dir` and an installed LaunchAgent still override it.
- The first run of the CLI with the default data directory moves an existing legacy folder there. It holds the legacy folder's locks, stops the server for that folder (the launchd job or the detached process), copies the folder into a staging folder, verifies every file's digest and the database's integrity and per-table row counts, renames the legacy folder to a dated backup, then renames the staging folder into place. It retargets a LaunchAgent that pointed at the legacy folder, keeping its other settings, and restarts what was running. It prints where the backup is.
- The move is idempotent and resumes safely after an interruption at any step. If it fails, the CLI warns and keeps using the legacy folder for that run.
- The plugin's launcher and mod look in `~/.<product>/data` first and fall back to the legacy folder until the move has happened.
- Docs and release notes. Version v1.2.2 and plugin 1.2.2.
- The board tool permission receipt moves from the Claude Code configuration folder into `~/.<product>/claude-permissions`, one receipt per Claude Code folder, and an existing receipt is adopted. It does not follow the data directory, because the rule it tracks is in Claude's settings and setup can grant the permission and uninstall can remove it with different data directories.
- Uninstall also runs from the plugin's CLI, removes `~/.<product>/bin` and `~/.<product>/go` when nothing else uses them, and with data deletion removes the lock files, the `-journal` file, declined permission choices and then the empty product folder.
- The LaunchAgent plist, `~/.puma-dev` and Claude's settings stay where they are. Embedding hosts pass their own data directory and are unaffected.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `persistent-local-service`: the default data directory and the one-time move of the legacy folder, including the LaunchAgent.

## Impact

- `internal/config`, `internal/service` (retargeting a LaunchAgent), a new `cmd/takk/migrate.go` called from `main`.
- `plugin/scripts/board-cli.sh` and `plugin/hooks/connect.ts`.
- Tests for each interruption point, verification failures, a running server and the LaunchAgent.
- README, `docs/`, RELEASE.md.
