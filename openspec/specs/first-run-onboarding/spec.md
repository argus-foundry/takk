# first-run-onboarding Specification

## Purpose
TBD - created by archiving change first-run-onboarding. Update Purpose after archive.
## Requirements
### Requirement: Pinned setup invitation

First run SHALL show a sample board and a pinned decision titled “Set up your preferences now?” with exactly Yes and Hell yes. Deferral SHALL preserve the defaults and leave the walkthrough available when restored. Decide SHALL reuse its normal cards and show a gentle nudge in its whole-page empty state.

#### Scenario: Begin or defer

- **WHEN** the operator answers Yes or Hell yes
- **THEN** Decide shows the address decision.
- **WHEN** the operator defers the invitation
- **THEN** provisioning remains usable with defaults.

### Requirement: Sequential preferences

The system SHALL present address, default board routing (project, session, named), board override, enabled and custom item kinds, idle Claude wake, and whether to open the board in the Claude desktop app's browser pane in that order. The desktop pane card SHALL state plainly that Claude can operate the board as the human in that pane, SHALL apply only to the Claude desktop app, and SHALL recommend leaving it off. Each card SHALL explain the setting, identify its current default and recommend an option. The next decision SHALL appear after the last answer. The system SHALL persist preferences to config.toml and apply settings live where possible.

#### Scenario: Answer a preference

- **WHEN** the operator submits a valid choice
- **THEN** the preference is persisted and the next card appears.

#### Scenario: Decide about the desktop pane

- **WHEN** the operator reaches the desktop pane card
- **THEN** the card explains the risk, recommends opening the board in their own browser, and saves the choice to `setup.desktop_pane`, defaulting to off

### Requirement: Local and proxied origins

The address decision SHALL offer only Lazy localhost (`http://takk.localhost:7337`) and Sexy domain (`https://takk.board`). Choosing the domain SHALL write the listener port to the user-owned puma-dev mapping and post one todo for each missing prerequisite. Each todo SHALL show its exact command on its own copyable line. The system SHALL poll each prerequisite independently and automatically resolve its todo when the check passes. The next preference card SHALL appear while the address setup is pending. The server SHALL never execute sudo or edit system resolvers or launch agents. A static note SHALL warn if the ending appears on the IANA root list. After all prerequisite checks pass and the HTTPS health endpoint confirms the current listener, the system SHALL post an FYI linking to `https://takk.board` and activate the preferred address for links and the plugin. The plugin's board pane SHALL show its configured origin as a browser entry address. Browser origin and cookie checks SHALL continue to support the loopback address and both local hostnames.

#### Scenario: Only missing steps become todos

- **WHEN** the operator selects Sexy domain
- **THEN** the system posts “Install puma-dev” with `brew install puma-dev` only if the binary is absent.
- **AND** it posts “Let puma-dev answer for .board” with `sudo puma-dev -setup -d test:board` only if the board resolver is missing, using `test` when no other endings are configured and retaining any existing endings.
- **AND** it posts “Restart puma-dev with .board added” with `puma-dev -install -d test:board` only if the launch agent lacks `board`, likewise retaining any existing endings.
- **AND** the next preference decision is available immediately.

#### Scenario: Existing puma-dev installation handles test

- **WHEN** puma-dev is installed with `-d test` alone and the board resolver is missing
- **THEN** setup posts the resolver and launch todos with `test:board` in their respective commands.

#### Scenario: Checks close todos independently

- **WHEN** the binary appears, `/etc/resolver/board` appears, or the launch agent includes `board`
- **THEN** the corresponding todo resolves without waiting for the other checks or HTTPS.

#### Scenario: HTTPS activation waits for local setup

- **WHEN** all prerequisite checks have passed, including when there were no todos to post, and the HTTPS health check confirms the current listener
- **THEN** a short FYI links to the new address, and fresh review links and the plugin's board pane use it.

### Requirement: Confirm the first agent post

The walkthrough SHALL finish with an action titled “Open Claude and ask it to add something to your board.” and offer a copyable example prompt. The system SHALL resolve the action and show a short completion FYI when an agent posts a real item after the action appears. Demo and system posts SHALL never count.

#### Scenario: Claude posts the first real item

- **WHEN** an agent posts an item after the final action appears
- **THEN** the final action resolves and the completion FYI appears.

### Requirement: Offer persistent service in preferences

On macOS, when a local board is eligible to install a LaunchAgent, onboarding SHALL offer to keep the board running after login after the desktop pane preference. The decision SHALL recommend Yes. Selecting Yes SHALL use the CLI service installation path after the answer commits. Selecting No SHALL leave the detached server running and continue the walkthrough.

#### Scenario: Keep the board running

- **WHEN** the operator answers Yes to the login service preference
- **THEN** the board records the answer and hands off to the launchd-managed server using the same data directory.

#### Scenario: Keep using the detached board

- **WHEN** the operator declines or the platform does not support the LaunchAgent
- **THEN** onboarding continues to the first-post action without installing a service.

### Requirement: Onboarding and Settings share preferences

Onboarding SHALL obtain choice metadata and apply shared preferences using the same setting definitions as the Settings page where applicable.

#### Scenario: Set up the domain after onboarding

- **WHEN** the owner switches from Lazy localhost to Sexy domain in Settings
- **THEN** the server starts the existing puma-dev checks and posts the required setup todos on the setup board
- **AND** the domain becomes the review origin once the HTTPS probe confirms the running server
- **AND** Settings offers the existing one-click review handoff to the verified domain

### Requirement: Archive Getting started when finished

When the walkthrough is complete and the human closes the last open card on the Getting started board, the service SHALL archive that board and record a board event. Open domain setup todos SHALL keep the board active. The demo board and the Getting started board SHALL otherwise be ordinary archivable boards.

#### Scenario: Human reads the completion FYI

- **WHEN** an agent's first post has completed the walkthrough and the human dismisses the completion FYI
- **THEN** the Getting started board is archived

