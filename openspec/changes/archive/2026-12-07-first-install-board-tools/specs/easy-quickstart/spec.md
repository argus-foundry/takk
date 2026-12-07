## MODIFIED Requirements

### Requirement: Plugin-managed CLI install

The plugin SHALL keep the CLI it installs at `bin/<product>` inside a product-owned folder `.<product>` in the user's home directory, with the product name derived from the module path. The plugin's version SHALL equal the release version it installs. On quickstart outside a checkout, the plugin SHALL reuse the managed binary when its `--version` reports that release or a newer one, and otherwise SHALL install that release, restarting a running server that is on an older release under the all-or-nothing rule of `release-updates`. It SHALL detect the platform from the operating system and machine name, mapping `Darwin` and `Linux` to `darwin` and `linux`, and `x86_64` or `amd64` to `amd64` and `arm64` or `aarch64` to `arm64`. For a supported platform it SHALL download the release's binary and checksums file over HTTPS, SHALL install the binary only when its SHA-256 digest matches the checksums entry for that file and the binary reports the expected version, and SHALL replace any existing binary with a single rename in the same folder, leaving no temporary file. When the platform is unsupported, or the download, checksum or version check fails, the plugin SHALL fall back to `go install` of the same version with `GOBIN` set to a staging folder inside the managed `bin` folder, `GOPATH`, `GOMODCACHE` and `GOCACHE` set inside the managed folder and module cache files left writable, and SHALL then move the binary into place with the same rename. The plugin SHALL NOT write under the user's Go path. When both the download and Go are unavailable, quickstart SHALL fail with one message naming the release, the platform and how to install Go. When an upgrade cannot be fetched but a managed binary exists, quickstart SHALL warn and continue with that binary. Other launcher commands SHALL use the recorded CLI path, then the managed binary, then the CLI on PATH, then a checkout's built binary. They SHALL NOT download anything, with two exceptions for the MCP launch: it SHALL upgrade an older managed binary in the background as `release-updates` describes, and when none of those CLIs exists and the plugin is not disabled for the session, it SHALL install the plugin's release as above before serving, so that the session which later runs quickstart already has the board tools. That install SHALL write nothing to standard output, SHALL NOT read the launch's standard input, and SHALL NOT start the service. The mod's service autostart SHALL launch the recorded CLI path, falling back to the CLI on PATH.

#### Scenario: First install without Go

- **WHEN** a user on darwin/arm64 without Go runs the Claude quickstart for plugin version 1.2.0
- **THEN** the plugin downloads the `<product>-darwin-arm64` binary and `checksums.txt` from the v1.2.0 release, verifies the digest, installs `~/.<product>/bin/<product>` and runs its quickstart.

#### Scenario: Matching binary is reused

- **WHEN** the managed binary already reports the plugin's version
- **THEN** quickstart downloads nothing and runs it.

#### Scenario: Upgrade after a plugin update

- **WHEN** the managed binary reports an older version than the plugin
- **THEN** quickstart installs the new release over it with one rename, restarts a running older server and leaves no temporary file in the folder.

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

- **WHEN** the plugin launches MCP, no CLI path is recorded, and a managed binary that is not older than the plugin or a CLI on PATH exists
- **THEN** it runs the managed binary if present, otherwise the CLI on PATH, without any network access.

#### Scenario: MCP launch on a fresh install

- **WHEN** the plugin launches MCP in a home with no CLI
- **THEN** it installs the verified release as `~/.<product>/bin/<product>` and serves the board tools from it.

#### Scenario: Quickstart in the same session

- **WHEN** a person installs the plugin, starts a session and runs quickstart in it
- **THEN** that session can post to the board without reconnecting or restarting.

#### Scenario: First install cannot be fetched

- **WHEN** the MCP launch has no CLI and neither the download nor Go works
- **THEN** it exits non-zero, leaves no partial binary and says on standard error how to retry.

#### Scenario: Disabled plugin does not download

- **WHEN** the plugin is disabled for the session and no CLI exists
- **THEN** the MCP launch downloads nothing.

## ADDED Requirements

### Requirement: Recovery when board tools are missing

The quickstart skill and the board usage skill SHALL tell the agent that when the board tools are not available in the session, and the plugin is not disabled there, it tells the person to reconnect the plugin's server from `/mcp` or to restart Claude Code, and does not run the MCP command by hand or reach the board another way.

#### Scenario: Setup ran but the tools are absent

- **WHEN** the quickstart skill finishes and the session has no board tools
- **THEN** the agent ends by telling the person to run `/mcp` and reconnect the board server, or to restart Claude Code.
