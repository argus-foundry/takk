# persistent-local-service Specification

## Purpose
TBD - created by archiving change persistent-local-service. Update Purpose after archive.
## Requirements
### Requirement: Optional login service

The checkout quickstart SHALL offer to install a per-user macOS LaunchAgent after provisioning the board when attached to a terminal. The offer SHALL default to declining. The `--yes` and `--no` flags and unattended quickstart SHALL suppress the prompt and preserve detached operation when no service is installed. The CLI SHALL offer explicit service installation. The LaunchAgent SHALL use the absolute binary path, run the server at load, keep it running and store its logs in the selected data directory.

#### Scenario: Accept the service offer

- **WHEN** an operator accepts the service offer after the detached server starts
- **THEN** the service takes over the same data directory and the detached server exits without leaving a competing instance.

#### Scenario: Use defaults or decline

- **WHEN** the operator declines, presses Enter, runs without a terminal, or passes `--yes` or `--no`
- **THEN** an unregistered server stays detached.

### Requirement: Start, stop and status

The checkout start and stop scripts SHALL use the CLI lifecycle. Start SHALL start or reuse the installed LaunchAgent when present, otherwise use the detached lifecycle. Stop SHALL unload the loaded job while leaving its plist installed, or stop the detached server. Start and stop SHALL be idempotent. CLI status SHALL report whether a running server is managed by launchd. Start and running status SHALL print the browser review origin and a recovery command that works without adding the checkout executable to PATH.

#### Scenario: Restart an installed service

- **WHEN** the operator stops an installed service and later runs start or quickstart
- **THEN** the stored LaunchAgent starts again and the detached lifecycle does not spawn a second server.

#### Scenario: Reopen the local board

- **WHEN** the operator checks the running status or restarts the server
- **THEN** the printed address uses the same browser origin as quickstart for that installation and the operator can print a fresh one-use link from any project.

#### Scenario: Use the scripts without macOS

- **WHEN** the operator uses explicit launchd service commands on another platform
- **THEN** the CLI explains that launchd is macOS-only.
- **WHEN** the operator uses the checkout lifecycle scripts on that platform
- **THEN** they use the detached lifecycle.

### Requirement: Remove a checkout installation

The uninstall script SHALL stop the server, remove its LaunchAgent and remove the checkout binary and user-scoped Claude plugin installed by quickstart. Uninstall SHALL preserve existing data and configuration by default, and require affirmative confirmation before removing quickstart data. Uninstall SHALL be safe to repeat.

#### Scenario: Keep data when uninstalling

- **WHEN** the operator runs uninstall and does not confirm data removal
- **THEN** the server is stopped and quickstart-installed components are removed while data and configuration are preserved.

#### Scenario: Preserve an existing Claude plugin

- **WHEN** Claude Code already had the plugin before quickstart
- **THEN** checkout uninstall leaves the existing plugin installed.

### Requirement: Default data directory

When neither a data directory flag nor the data directory environment variable is given, the CLI SHALL use `data` inside the product-owned folder `.<product>` in the user's home directory, on every platform. An installed LaunchAgent's data directory SHALL still take precedence for lifecycle commands. The plugin's launcher and mod SHALL use that folder when it exists or when no legacy folder exists, and SHALL otherwise use the legacy folder, `<product>` in the operating system's user configuration directory.

#### Scenario: Fresh install

- **WHEN** a user with no earlier data runs quickstart without a data directory override
- **THEN** the board's database, configuration, credentials and logs are created in `~/.<product>/data`.

#### Scenario: Explicit data directory

- **WHEN** the data directory environment variable is set
- **THEN** the CLI uses it and neither reads nor moves the legacy folder.

### Requirement: Move the legacy data directory

When the CLI starts without a data directory override, the new folder does not exist and the legacy folder does, it SHALL move the legacy folder before running the command. Movers SHALL be serialized by a lock in the product folder. The mover SHALL hold the legacy folder's lifecycle lock, stop a loaded LaunchAgent and a detached server that serve the legacy folder, and hold the legacy server lock while it copies. It SHALL copy every file and folder except the lock files and the server's runtime record into a staging folder, preserving modes. It SHALL verify that every copied file's SHA-256 digest matches its source, and that the copied database passes SQLite's integrity check and has the same row count as the source in every table. It SHALL then record the staging folder as verified, rename the legacy folder to a backup named with the UTC time of the move, and rename the staging folder to the new folder. It SHALL rewrite a LaunchAgent that named the legacy folder to name the new folder, keeping its binary and setting overrides, by replacing the plist file in one rename, and SHALL load it again only if it was loaded. It SHALL start a detached server on the new folder if one was running. It SHALL print the new location and the backup's path to standard error. The move SHALL be idempotent. After an interruption it SHALL finish a verified staging folder whose legacy folder is already a backup, and otherwise SHALL start again from the legacy folder. A LaunchAgent that still names the moved folder SHALL be retargeted on a later run. If the move fails before the legacy folder is renamed, the CLI SHALL leave the legacy folder unchanged, use it for that run and print a one-line warning to standard error. It SHALL check that every file it will copy is readable before stopping anything. It SHALL hold SQLite's write lock on the legacy database from before the copy until the legacy folder is a backup, so writers that do not use the server lock cannot commit to the folder being moved. Before the verified marker is written, every copied folder SHALL be flushed to disk, and the marker SHALL name the backup the move is about to make. A verified staging folder SHALL never be discarded once its backup exists: if the legacy folder reappears after that point, for example recreated by a LaunchAgent at login or by an older CLI, the mover SHALL stop what serves it, rename it to a `.reappeared-` folder named with the UTC time, report that, and finish from the staging folder. If the legacy folder still exists and the named backup does not, the mover SHALL copy again from the legacy folder. An unverified staging folder SHALL be kept, and the command SHALL stop with a message naming the backup, when a backup exists and no legacy folder does. When retargeting a LaunchAgent that is loaded, the mover SHALL boot it out before replacing the plist and SHALL bootstrap it again afterwards. After a failed attempt that left the legacy folder intact, other commands SHALL NOT retry the move for an hour and SHALL use the legacy folder, while quickstart SHALL always retry. The uninstall command SHALL NOT move data; while only the legacy folder exists, it SHALL act on it, and deleting data in the default data directory SHALL also remove the backups and set-aside folders a move kept.

#### Scenario: Existing user upgrades

- **WHEN** a user with board data in the legacy folder runs any command from the new CLI
- **THEN** the data is in `~/.<product>/data` with identical file digests and row counts, the legacy folder is renamed to a dated backup, and the message names both.

#### Scenario: Running server and LaunchAgent

- **WHEN** a loaded LaunchAgent serves the legacy folder at the time of the move
- **THEN** the mover boots it out before copying, rewrites the plist with the new data directory and log paths and the same port override, and loads it again.

#### Scenario: Interrupted after verification

- **WHEN** the process stops after the legacy folder became a backup but before the staging folder was renamed
- **THEN** the next run renames the verified staging folder into place and leaves one backup.

#### Scenario: Interrupted before verification

- **WHEN** the process stops while copying
- **THEN** the next run discards the staging folder, copies again and completes, and the legacy folder is never renamed before a successful verification.

#### Scenario: Verification fails

- **WHEN** a copied file's digest or the copied database's row counts differ from the source
- **THEN** the legacy folder is left in place and used for that run, no backup is made and the CLI warns on standard error.

#### Scenario: Two commands start together

- **WHEN** two commands start the move at the same time
- **THEN** one moves the folder and the other waits, finds the new folder and continues without moving anything.

#### Scenario: Legacy folder recreated after the backup

- **WHEN** the process stops after the legacy folder became a backup, and a login then starts the old LaunchAgent, which recreates the legacy folder empty
- **THEN** the next run boots out the job, sets the recreated folder aside, moves the verified copy into place, retargets and reloads the LaunchAgent, and the board keeps every row.

#### Scenario: A writer during the copy

- **WHEN** a command that does not take the server lock tries to write to the legacy database while the move copies it
- **THEN** the write waits for or fails on the database lock and never lands only in the backup.

#### Scenario: A lasting failure

- **WHEN** a file in the legacy folder cannot be read
- **THEN** the mover fails before stopping any server, other commands skip the move for an hour, and quickstart retries it.

### Requirement: Board tool permission receipt in the product folder

The CLI SHALL record the board tool permission decision in `~/.<product>/claude-permissions`, whatever the data directory, in a receipt named for the Claude Code configuration folder it applies to, with its lock beside it, and SHALL NOT write a receipt or lock in the Claude Code configuration folder. When it finds a receipt that an older CLI left in the Claude Code configuration folder, it SHALL take that receipt's lock, adopt the decision unless the product folder already holds one, and remove the old receipt and lock. Removing the permission SHALL remove the receipt and its lock.

#### Scenario: Upgrade with an existing decision

- **WHEN** a user who declined, or let setup add the rule, with an older CLI runs setup with the new CLI
- **THEN** setup does not ask again, the decision is in the product folder and the Claude Code configuration folder holds no receipt.

#### Scenario: Different data directories

- **WHEN** setup grants the permission without a data directory flag and uninstall later runs with `--data-dir`
- **THEN** uninstall finds the receipt and removes the rule.

#### Scenario: Uninstall finds an old receipt

- **WHEN** uninstall runs and only the old receipt records that setup added the rule
- **THEN** uninstall removes the rule and the old receipt.

### Requirement: Uninstall cleans the product folder

Uninstall SHALL also run from the plugin's CLI in `~/.<product>/bin`. It SHALL delete `~/.<product>/bin` and `~/.<product>/go`, including Go's read-only module cache, when it runs from the plugin's CLI or has uninstalled the plugin that the checkout's quickstart installed. When deleting data it SHALL also delete the database's `-journal` file, both lock files and the data move's backups. For the default data directory it SHALL then forget declined permission choices, keeping receipts for rules setup added in other Claude Code folders, and remove the data directory and the product folder if they are empty, leaving custom themes, an unfinished move's staging folder, and a running move's lock in place.

#### Scenario: Remove the plugin's CLI and data

- **WHEN** a plugin user runs the plugin's CLI with uninstall and data deletion
- **THEN** the server stops, the board tool rule setup added is removed, and `~/.<product>` no longer exists.

#### Scenario: Custom themes survive

- **WHEN** data deletion leaves custom themes in the default data directory
- **THEN** the themes and the folders holding them remain.
