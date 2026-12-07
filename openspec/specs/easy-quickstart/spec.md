# Easy quickstart specification

## Purpose

Define how a local operator provisions the board service, reviews example items and discovers client setup from one command.
## Requirements
### Requirement: One-command local setup

The checkout script, CLI quickstart, and Claude Code quickstart SHALL share question-free CLI provisioning. The checkout script SHALL check for Go and build the branded binary. The Claude command SHALL run the checkout script when started in a checkout and SHALL otherwise provision the plugin-managed CLI described in the plugin-managed CLI install requirement. If no CLI can be provisioned, the command SHALL show one clear message. Provisioning SHALL preserve existing preferences and reuse valid local agent and reviewer credentials. Durable credentials SHALL stay private at mode 0600 and SHALL never appear in output.

#### Scenario: Run setup again

- **WHEN** the operator repeats quickstart for the same checkout and data directory
- **THEN** the service and credentials are reused and a fresh review URL is available.

#### Scenario: Claude quickstart in a checkout

- **WHEN** the operator runs the Claude command from the module's own checkout
- **THEN** it runs the checkout script and installs nothing into the managed folder.

### Requirement: Detached local service

Quickstart SHALL start or reuse a user-owned server on 127.0.0.1, record its PID and log in the data directory and wait for health. Quickstart SHALL use detached operation when no LaunchAgent owns the selected server and SHALL start or reuse the launchd job when the selected server is registered as a service. The CLI SHALL provide status and graceful stop scoped to the local server for that data directory.

#### Scenario: Stop after the setup command exits

- **WHEN** the operator runs stop against the data directory after quickstart exits
- **THEN** the local server stops and the existing data remains available for the next start.

#### Scenario: Another service occupies the port

- **WHEN** an unrelated service answers on the requested port
- **THEN** quickstart reports the conflict without adopting that process.

### Requirement: Optional demo and browser

Quickstart SHALL create a dedicated demo board by default with one explanatory decision, FYI, action and todo. The decision SHALL have options and a recommendation. The demo SHALL be removable through `demo --reset`. Quickstart SHALL open `/decide` with a fresh ticket or print the URL if disabled or unavailable. It SHALL issue the ticket after the login service prompt and any requested plugin installation have finished. Quickstart SHALL print a recovery command that uses the running CLI's executable path when printing the review URL.

#### Scenario: Headless non-interactive setup

- **WHEN** setup runs without a terminal and with `--no-browser`
- **THEN** setup provisions without prompts and prints a one-use review URL and a recovery command that works without adding the CLI to PATH.

#### Scenario: Pause at a login service prompt

- **WHEN** the operator leaves the login service prompt open past the ticket lifetime
- **THEN** the browser can still use the link issued when quickstart resumes.

#### Scenario: Install the Claude plugin

- **WHEN** quickstart performs an optional plugin installation
- **THEN** it issues the review link after the install attempt completes.

#### Scenario: Opt out of the demo

- **WHEN** the operator uses `--no-demo`
- **THEN** setup skips demo creation and opens or prints review for their project board and onboarding.

### Requirement: Client and preference guidance

Quickstart SHALL complete without a Claude Code plugin installation prompt. It SHALL provide the install and uninstall instructions, Claude launch guidance, Codex docs path, preference file, start and stop commands and log path.

#### Scenario: Quickstart with Claude Code

- **WHEN** quickstart runs inside an installed Claude Code plugin
- **THEN** it provisions the local board without requesting installation consent in the terminal.

#### Scenario: Respond to the Claude plugin offer

- **WHEN** Claude Code is available, the plugin is absent and the operator explicitly passes `--install-plugin`
- **THEN** quickstart runs the displayed install command and prints launch and uninstall guidance.

#### Scenario: Accept defaults with Claude available

- **WHEN** the operator runs quickstart with Claude Code on PATH
- **THEN** quickstart skips installation unless `--install-plugin` is given.

#### Scenario: Quickstart runs with an installed plugin

- **WHEN** the operator passes `--install-plugin` and the plugin is already installed
- **THEN** quickstart skips installation and prints launch guidance.

#### Scenario: Claude Code is missing

- **WHEN** the Claude Code CLI is absent
- **THEN** quickstart explains that Claude Code is unavailable and completes the board setup.

#### Scenario: Run from a standalone CLI

- **WHEN** the executable has no checkout containing the plugin and Codex guide
- **THEN** quickstart provides the marketplace command and points to the published Codex guide. It SHALL offer a one-session launch only when the local plugin manifest exists.

### Requirement: Open Decide from the CLI

The CLI SHALL provide `open`, also reachable as `./open.sh` in a checkout, that starts or reuses the local server for the data directory through the same path as quickstart, mints a fresh one-use review link for the current project's board and opens it in the default browser. It SHALL NOT leave a second server running. `--print` SHALL print only the link and not open a browser. `--board` SHALL focus a board by id or exact name among the boards the local reviewer can read and SHALL fail without opening anything for an unknown or ambiguous board. `--data-dir` SHALL select the data directory. On macOS it SHALL focus and navigate an open Decide tab for the same address in Safari or a Chromium-family default browser when scripting allows, and otherwise open a new tab. On Linux it SHALL use `xdg-open`. When no browser can be opened it SHALL print the link and the 90-second note.

#### Scenario: The server is not running

- **WHEN** the operator runs `open --print` and no server is running for the data directory
- **THEN** the server starts and one valid one-use link for the project's board is printed.

#### Scenario: The link is used twice

- **WHEN** a link printed by `open --print` has been exchanged once
- **THEN** a second exchange is refused and a new `open --print` prints a different link.

#### Scenario: Tab reuse is denied or unavailable

- **WHEN** browser scripting is denied or the default browser is unsupported
- **THEN** `open` opens the link in a new tab without an error.

#### Scenario: Unknown board

- **WHEN** `--board` names no readable board
- **THEN** `open` exits with an error naming the board and opens nothing.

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

### Requirement: Published release binaries

Pushing a semantic version tag SHALL run a workflow that refuses a tag that differs from the plugin manifest's version, builds static binaries for darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 named `<product>-<os>-<arch>` with the tag linked in as the version, writes their SHA-256 digests to `checksums.txt`, and attaches all five files to the tag's GitHub release after the built Linux binary reports the tag. Running the workflow again for the same tag SHALL replace the assets. The same build SHALL be available locally as `make dist VERSION=vX.Y.Z`. A test SHALL keep the plugin manifest's version equal to the newest release-notes version.

#### Scenario: Build release assets locally

- **WHEN** the release owner runs `make dist VERSION=v1.2.0`
- **THEN** `dist/` holds the four binaries and a `checksums.txt` whose entries verify with `sha256sum -c`, and the host's binary prints `<product> v1.2.0`.

#### Scenario: Tag and plugin disagree

- **WHEN** a tag `v1.3.0` is pushed while the plugin manifest still reads 1.2.0
- **THEN** the release workflow fails before publishing anything.

### Requirement: Recovery when board tools are missing

The quickstart skill and the board usage skill SHALL tell the agent that when the board tools are not available in the session, and the plugin is not disabled there, it tells the person to reconnect the plugin's server from `/mcp` or to restart Claude Code, and does not run the MCP command by hand or reach the board another way.

#### Scenario: Setup ran but the tools are absent

- **WHEN** the quickstart skill finishes and the session has no board tools
- **THEN** the agent ends by telling the person to run `/mcp` and reconnect the board server, or to restart Claude Code.

