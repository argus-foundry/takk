## MODIFIED Requirements

### Requirement: One-command local setup

The checkout script, CLI quickstart, and Claude Code quickstart SHALL share question-free CLI provisioning. The checkout script SHALL check for Go and build the branded binary. The Claude command SHALL run the checkout script when started in a checkout and SHALL otherwise provision the plugin-managed CLI described in the plugin-managed CLI install requirement. If no CLI can be provisioned, the command SHALL show one clear message. Provisioning SHALL preserve existing preferences and reuse valid local agent and reviewer credentials. Durable credentials SHALL stay private at mode 0600 and SHALL never appear in output.

#### Scenario: Run setup again

- **WHEN** the operator repeats quickstart for the same checkout and data directory
- **THEN** the service and credentials are reused and a fresh review URL is available.

#### Scenario: Claude quickstart in a checkout

- **WHEN** the operator runs the Claude command from the module's own checkout
- **THEN** it runs the checkout script and installs nothing into the managed folder.

## ADDED Requirements

### Requirement: Plugin-managed CLI install

The plugin SHALL keep the CLI it installs at `bin/<product>` inside a product-owned folder `.<product>` in the user's home directory, with the product name derived from the module path. The plugin's version SHALL equal the release version it installs. On quickstart outside a checkout, the plugin SHALL reuse the managed binary when its `--version` reports that release, and otherwise SHALL install that release. It SHALL detect the platform from the operating system and machine name, mapping `Darwin` and `Linux` to `darwin` and `linux`, and `x86_64` or `amd64` to `amd64` and `arm64` or `aarch64` to `arm64`. For a supported platform it SHALL download the release's binary and checksums file over HTTPS, SHALL install the binary only when its SHA-256 digest matches the checksums entry for that file and the binary reports the expected version, and SHALL replace any existing binary with a single rename in the same folder, leaving no temporary file. When the platform is unsupported, or the download, checksum or version check fails, the plugin SHALL fall back to `go install` of the same version with `GOBIN` set to a staging folder inside the managed `bin` folder, `GOPATH`, `GOMODCACHE` and `GOCACHE` set inside the managed folder and module cache files left writable, and SHALL then move the binary into place with the same rename. The plugin SHALL NOT write under the user's Go path. When both the download and Go are unavailable, quickstart SHALL fail with one message naming the release, the platform and how to install Go. When an upgrade cannot be fetched but a managed binary exists, quickstart SHALL warn and continue with that binary. Other launcher commands SHALL use the recorded CLI path, then the managed binary, then the CLI on PATH, then a checkout's built binary, and SHALL NOT download anything. The mod's service autostart SHALL launch the recorded CLI path, falling back to the CLI on PATH.

#### Scenario: First install without Go

- **WHEN** a user on darwin/arm64 without Go runs the Claude quickstart for plugin version 1.2.0
- **THEN** the plugin downloads the `<product>-darwin-arm64` binary and `checksums.txt` from the v1.2.0 release, verifies the digest, installs `~/.<product>/bin/<product>` and runs its quickstart.

#### Scenario: Matching binary is reused

- **WHEN** the managed binary already reports the plugin's version
- **THEN** quickstart downloads nothing and runs it.

#### Scenario: Upgrade after a plugin update

- **WHEN** the managed binary reports an older version than the plugin
- **THEN** quickstart installs the new release over it with one rename and leaves no temporary file in the folder.

#### Scenario: Checksum mismatch

- **WHEN** the downloaded binary's digest does not match its checksums entry
- **THEN** the plugin discards it, keeps any existing binary untouched and falls back to `go install`.

#### Scenario: Unsupported platform falls back to Go

- **WHEN** the platform has no published binary and Go is installed
- **THEN** the plugin runs `go install` of the plugin's version with `GOBIN`, `GOPATH`, `GOMODCACHE` and `GOCACHE` inside `~/.<product>` and nothing is created under `~/go`.

#### Scenario: Neither download nor Go

- **WHEN** the download fails and Go is not installed
- **THEN** quickstart exits non-zero with one message that names the release and platform and links to the Go download page.

#### Scenario: MCP launch stays offline

- **WHEN** the plugin launches MCP and no CLI path is recorded
- **THEN** it runs the managed binary if present, otherwise the CLI on PATH, without any network access.

### Requirement: Published release binaries

Pushing a semantic version tag SHALL run a workflow that refuses a tag that differs from the plugin manifest's version, builds static binaries for darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 named `<product>-<os>-<arch>` with the tag linked in as the version, writes their SHA-256 digests to `checksums.txt`, and attaches all five files to the tag's GitHub release after the built Linux binary reports the tag. Running the workflow again for the same tag SHALL replace the assets. The same build SHALL be available locally as `make dist VERSION=vX.Y.Z`. A test SHALL keep the plugin manifest's version equal to the newest release-notes version.

#### Scenario: Build release assets locally

- **WHEN** the release owner runs `make dist VERSION=v1.2.0`
- **THEN** `dist/` holds the four binaries and a `checksums.txt` whose entries verify with `sha256sum -c`, and the host's binary prints `<product> v1.2.0`.

#### Scenario: Tag and plugin disagree

- **WHEN** a tag `v1.3.0` is pushed while the plugin manifest still reads 1.2.0
- **THEN** the release workflow fails before publishing anything.
