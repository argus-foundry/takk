## ADDED Requirements

### Requirement: Default data directory

When neither a data directory flag nor the data directory environment variable is given, the CLI SHALL use `data` inside the product-owned folder `.<product>` in the user's home directory, on every platform. An installed LaunchAgent's data directory SHALL still take precedence for lifecycle commands. The plugin's launcher and mod SHALL use that folder when it exists or when no legacy folder exists, and SHALL otherwise use the legacy folder, `<product>` in the operating system's user configuration directory.

#### Scenario: Fresh install

- **WHEN** a user with no earlier data runs quickstart without a data directory override
- **THEN** the board's database, configuration, credentials and logs are created in `~/.<product>/data`.

#### Scenario: Explicit data directory

- **WHEN** the data directory environment variable is set
- **THEN** the CLI uses it and neither reads nor moves the legacy folder.

### Requirement: Move the legacy data directory

When the CLI starts without a data directory override, the new folder does not exist and the legacy folder does, it SHALL move the legacy folder before running the command. Movers SHALL be serialized by a lock in the product folder. The mover SHALL hold the legacy folder's lifecycle lock, stop a loaded LaunchAgent and a detached server that serve the legacy folder, and hold the legacy server lock while it copies. It SHALL copy every file and folder except the lock files and the server's runtime record into a staging folder, preserving modes. It SHALL verify that every copied file's SHA-256 digest matches its source, and that the copied database passes SQLite's integrity check and has the same row count as the source in every table. It SHALL then record the staging folder as verified, rename the legacy folder to a backup named with the UTC time of the move, and rename the staging folder to the new folder. It SHALL rewrite a LaunchAgent that named the legacy folder to name the new folder, keeping its binary and setting overrides, by replacing the plist file in one rename, and SHALL load it again only if it was loaded. It SHALL start a detached server on the new folder if one was running. It SHALL print the new location and the backup's path to standard error. The move SHALL be idempotent. After an interruption it SHALL finish a verified staging folder whose legacy folder is already a backup, and otherwise SHALL start again from the legacy folder. A LaunchAgent that still names the moved folder SHALL be retargeted on a later run. If the move fails before the legacy folder is renamed, the CLI SHALL leave the legacy folder unchanged, use it for that run and print a one-line warning to standard error.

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
