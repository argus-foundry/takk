## Context

The launcher `plugin/scripts/board-cli.sh` is the plugin's only way to find or install the CLI. Today it runs `go install …@latest` on quickstart and then looks in `go env GOBIN` or `$(go env GOPATH)/bin`. The repository has no CI and no published binaries. The plugin manifest has carried its own version, bumped only when `plugin/` changes.

## Goals

- Plugin users need neither Go nor a write under `~/go`.
- The installed CLI matches the plugin that installed it.
- An interrupted or corrupt download never leaves a broken CLI behind.

## Non-goals

- Moving the data directory, logs, themes, the LaunchAgent or puma-dev files. Moving user data needs the owner's approval, so this change only inventories those places.
- Changing checkout installs (`./quickstart.sh` and `bin/takk`).
- Upgrading the CLI on every MCP launch.

## Decisions

- **The plugin version is the release version.** The launcher reads `version` from its own `plugin.json` and installs the matching `v` tag. A test keeps the manifest equal to the newest release-notes heading, and the release workflow refuses a tag that does not match. The alternative, a separate pinned release in the launcher, adds a second number to keep in step.
- **Raw binaries, not archives.** Assets are named `<product>-<os>-<arch>` with a `checksums.txt` in `sha256sum` format. A raw binary needs no extraction step, so the launcher needs only `curl` and a SHA-256 tool.
- **`make dist` builds the release, not GoReleaser.** The same target runs locally and in the workflow, has no third-party dependency and can be checked before tagging. The workflow uses `gh release` to publish.
- **Install folder `~/.<product>`.** The binary goes to `~/.<product>/bin/<product>`. The Go fallback uses `GOPATH=~/.<product>/go`, `GOMODCACHE=~/.<product>/go/pkg/mod` and `GOCACHE=~/.<product>/go/cache` and adds `-modcacherw` so the folder can be deleted. Its `GOBIN` is a staging folder inside `~/.<product>/bin`, so the fallback replaces the binary with the same rename as a download.
- **Atomic replacement.** The launcher downloads into the destination folder, verifies the checksum, runs the candidate's `--version`, then renames it over the old binary. A running server keeps its old file until it restarts.
- **Upgrade on quickstart only.** Quickstart checks the managed binary's version and replaces it when it differs. Other launches never touch the network, so MCP start-up stays fast and offline-safe. If quickstart cannot fetch a new version but a managed binary exists, it warns and continues with that binary.
- **Lookup order.** Quickstart in a checkout runs `./quickstart.sh`. Otherwise quickstart uses the managed binary. Other commands use the recorded CLI path, then the managed binary, then PATH, then a checkout's `bin/`. The mod's autostart uses the recorded CLI path, because `~/.<product>/bin` is not on PATH.

## Risks

- Between merging and tagging, the plugin on `main` names a release that does not exist yet. Quickstart then falls back to `go install` of the same version, which also fails until the tag exists. The release steps tag promptly after merge.
- A private repository would make release downloads fail for users. The repository must stay public, as `go install` already requires.
