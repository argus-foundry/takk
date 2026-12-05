# Easy quickstart specification

## Purpose

Define how a local operator provisions the board service, reviews example items and discovers client setup from one command.
## Requirements
### Requirement: One-command local setup

The checkout script, CLI quickstart, and Claude Code quickstart SHALL share question-free CLI provisioning. The checkout script SHALL check for Go and build the branded binary. The Claude command SHALL use the binary on PATH, build it in a checkout, or install the latest Go module command, in that order. If Go is needed and unavailable, the command SHALL show one clear installation message. Provisioning SHALL preserve existing preferences and reuse valid local agent and reviewer credentials. Durable credentials SHALL stay private at mode 0600 and SHALL never appear in output.

#### Scenario: Run setup again

- **WHEN** the operator repeats quickstart for the same checkout and data directory
- **THEN** the service and credentials are reused and a fresh review URL is available.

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

