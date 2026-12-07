## Why

The Claude Code plugin installs the CLI with `go install`, which puts the binary in the user's `~/go/bin` and the module cache in `~/go/pkg/mod`. Writing into the user's own Go folder is presumptuous, and it makes Go a requirement for every plugin user. The plugin should keep what it installs in a folder the product owns, and most users should not need Go at all.

## What changes

- Each release tag publishes ready-built binaries for darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64, plus a SHA-256 checksums file, from a tag-triggered GitHub Actions workflow that runs a new `make dist` target.
- The plugin's version equals the release version it installs. The plugin's quickstart downloads the binary for the plugin's version and platform, verifies its checksum and moves it into `~/.<product>/bin/<product>` atomically. A matching binary is reused, and an older one is replaced.
- When no binary exists for the platform, or the download or verification fails, the plugin falls back to `go install` of the same version with `GOBIN`, `GOPATH`, `GOMODCACHE` and `GOCACHE` pointed inside `~/.<product>`. Nothing is written under `~/go`. Without Go as well, quickstart fails with one clear message.
- The plugin's other launches prefer the recorded CLI, then the plugin-managed binary, then one on PATH. The mod's autostart runs the recorded CLI instead of relying on PATH.
- README, docs, the product site, the quickstart skill and RELEASE.md describe the new install and release steps. Version v1.2.0 and plugin 1.2.0.
- Data, configuration, logs, themes, the LaunchAgent and puma-dev files stay where they are. This change only inventories them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `easy-quickstart`: the Claude command's provisioning order, the plugin-managed install folder, checksum-verified release downloads and the contained Go fallback, plus the published release binaries.

## Impact

- `plugin/scripts/board-cli.sh`, `plugin/hooks/register.tsx`, `plugin/.claude-plugin/plugin.json`.
- New `.github/workflows/release.yml` and a `dist` target in the `Makefile`.
- Tests in `cmd/takk` for platform detection, checksum verification, atomic replacement, the fallback environment and the version lock.
- README, `docs/`, the site, the quickstart skill and RELEASE.md.
- The first tagged release needs GitHub Actions enabled with write access to releases.
