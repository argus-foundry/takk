## Context

`config.DataDir` resolves the data directory for every command: an explicit flag, then `TAKK_DATA_DIR`, then `os.UserConfigDir()/takk`. Lifecycle commands prefer the data directory named in an installed LaunchAgent, whose plist sets `TAKK_DATA_DIR` and log paths inside that folder. Each data directory has `quickstart.lock`, which serializes lifecycle commands, and `serve.lock`, which a running server holds. The database uses SQLite's default rollback journal.

## Goals

- One-time, verified move with no lost writes, a kept backup and no manual step.
- Safe to interrupt and rerun at any point, and safe when several commands start at once.

## Non-goals

- Moving the LaunchAgent plist, `~/.puma-dev` or Claude's settings.
- Changing embedded hosts, which pass their own data directory. Argus uses `~/.argus/takk`.

## Decisions

- **Where it runs.** `main` runs the move before dispatching any command when neither `TAKK_DATA_DIR` nor `--data-dir` is given. Running it in `main` rather than in `run` keeps unit tests, which call `run` directly, away from the real home folder. The fast path, taken when the new folder exists and no LaunchAgent names the legacy folder, costs two `stat` calls and a plist read.
- **Serialization.** A flock on `~/.<product>/.data-move.lock` serializes movers. Under it the mover rechecks state, then takes the legacy `quickstart.lock` and, after stopping servers, the legacy `serve.lock`, so no server can open the database during the copy.
- **Stopping and restarting.** A loaded LaunchAgent for the legacy folder is booted out, and a detached server is stopped through its control endpoint, using the existing lifecycle helpers. After the switch, the LaunchAgent is rewritten for the new folder (same binary and overrides) and bootstrapped again only if it was loaded. A detached server is started again on the new folder.
- **Copy and verify.** Copy regular files and directories with their modes, skipping the two lock files and `server.pid`, into `~/.<product>/.data.staging`. Every copied file's SHA-256 must match its source. The copied `board.sqlite` must pass `PRAGMA integrity_check` and have the same row count as the source in every table. A marker file records a verified staging folder.
- **Switch order.** Rename the legacy folder to `<legacy>.moved-<UTC timestamp>`, then rename the staging folder to `~/.<product>/data`, then remove the marker. Both renames stay within one parent folder, so each is atomic.
- **Review hardening.** The mover checks readability before stopping anything, holds SQLite's write lock on the legacy database across the copy and the backup rename, flushes every copied folder, records the planned backup name in the marker, never discards a verified copy (a legacy folder that reappears after its backup is set aside as `.reappeared-…`), boots out a loaded job before rewriting its plist, backs off for an hour after a failure except on quickstart, and leaves uninstall to act on the data where it is.
- **Resume rules.** New folder present: done, then retarget a LaunchAgent that still names the legacy folder. Verified staging and no legacy folder: finish the switch. Legacy folder present: discard any staging folder and start over. Neither: fresh install.
- **Failure.** Any error before the legacy rename leaves the legacy folder untouched and in use: the CLI sets `TAKK_DATA_DIR` to it for that process and prints a one-line warning to standard error.
- **Plist replacement.** `Agent.Replace` writes a temporary file and renames it over the plist, so a crash leaves either the old or the new plist.
- **Plugin lookup.** The mod and launcher use `~/.<product>/data` when it exists, or when the legacy folder lacks it, and otherwise the legacy folder. After the move the legacy folder no longer exists, so both settle on the new folder.

## Risks

- A binary older than v1.2.2 run without `TAKK_DATA_DIR` after the move creates a new empty legacy folder. The new binary ignores it, because the new folder exists.
