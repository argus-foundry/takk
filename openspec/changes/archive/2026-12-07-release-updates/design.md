## Context

The plugin's launcher downloads a checksum-verified binary only during quickstart. Every other command runs whatever binary is recorded. The server publishes a runtime record (PID, loopback origin, control key) and answers `/healthz` with `X-Board-Version`.

## Goals / Non-Goals

**Goals:** a plugin update is enough for the binary and server to follow; one command updates a standalone install; users hear about releases without being nagged.

**Non-Goals:** updating the Claude Code plugin itself (Claude Code owns that), updating embedding hosts, auto-installing releases the user did not ask for.

## Decisions

### D1: Upgrade in the background from `mcp`

The launcher compares versions with two local reads and, when the managed binary is older, starts the upgrade detached and immediately runs the old binary for this session's `mcp`. A synchronous upgrade could exceed Claude Code's MCP startup timeout, especially through the `go install` fallback, and would then fail on every start. The cost is that the first session's stdio proxy stays on the old version; it talks to the restarted new server over the same protocol.

### D2: The new binary performs the swap

The launcher and `update` download to a staging file, verify checksum and version, and run `<staged> apply-update`. That one Go routine, under the data directory's lifecycle lock:

1. does nothing if the target is already that version or newer;
2. keeps the old binary as `<target>.previous` and renames the staged one over the target;
3. restarts the server if one is running an older release (launchd or detached);
4. if the new server does not answer healthy with the new version, renames the old binary back, starts it, and reports the error.

It runs in its own session and ignores interrupt signals during steps 2 to 4. An `update-pending` marker makes the next launch finish a swap that was killed.

Alternative: swap in shell. Rejected: restart with rollback is not safely expressible there, and cannot be tested well.

### D3: Never downgrade

Both the launcher and quickstart act only when the plugin is newer. `update` can move the binary ahead of the plugin, and two Claude installs can carry different plugin versions.

### D4: Only the managed binary follows the plugin

A recorded CLI that is not the managed binary (a checkout, a `go install`) is the user's own and is left alone.

### D5: Errors surface in the band and Decide

MCP stderr is not shown to people. A failed upgrade writes one line to `update-error` in the data directory. The band reads that file directly, so it works while an older server is still running. A newer server also returns it from `/api/v1/release`. The next successful upgrade removes it.

### D6: Release check

The standalone server asks `api.github.com/repos/<repo>/releases/latest`, with no identifiers beyond a product User-Agent, when the cached answer is more than 24 hours old. The attempt time is cached even on failure, so an offline machine asks once a day and logs nothing. Embedding hosts never run it. Builds without a semantic version never see a notice.

`update_check` is read live from the configuration and left out of the settings digest, so older and newer binaries agree on it.

## Risks / Trade-offs

- A new server may migrate the database before failing; the restored old binary then opens a newer schema. Migrations are additive, and a failure after migration is unlikely.
- Anyone who can publish a release can ship a binary; checksums guard transfer, not the publisher. Same trust as quickstart today.
- The swap has its own deadline, ignores Ctrl-C once it starts, and restoring gets a fresh one. If the previous server does not come back, the pending marker stays so the next launch starts it.
- A server records the product environment variables it started with (never credentials), and an upgrade restarts it with them. A 1.3.0 server has no such record, so that one upgrade restarts it with the upgrading session's environment.
- Quickstart restarting an older server has no older binary to return to; it reports the failure.
- A 1.3.0 server has no `/api/v1/release`; the band ignores the 404.
