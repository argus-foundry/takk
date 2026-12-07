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

The system SHALL present address, default board routing, board override, idle Claude wake, and whether to open the board in the Claude desktop app's browser pane in that order. Routing SHALL offer Per repo (agents started in the same repo share a board, recommended), Per session (each agent has its own board, with a note that it suits workflows with a coordinating agent) and Allow agents to choose. Allow agents to choose SHALL save Per repo with board overrides on, SHALL say that an agent that does not choose posts to its repo's board, and SHALL skip the override card. The override card SHALL follow the other two routing answers, and its option to let agents switch boards SHALL say that this includes telling them which board to use and letting them select it. The address card's body SHALL read only "Choose the URL for your board." The wake card's second option SHALL be "Wait until I next chat with the agent" and its summary SHALL say only that the agent stays idle until the human sends it a message. The desktop pane card SHALL apply only to the Claude desktop app, SHALL NOT repeat the operate-as-you warning that Settings carries, SHALL describe the in-app pane as a way to see the decision board inside Claude desktop itself, SHALL mark opening in the person's own browser as the default, and SHALL NOT recommend either option. Item types SHALL NOT be an onboarding card; they are managed in Settings. Each other card SHALL explain the setting and identify its current default. The next decision SHALL appear after the last answer. The system SHALL persist preferences to config.toml and apply settings live where possible.

#### Scenario: Answer a preference

- **WHEN** the operator submits a valid choice
- **THEN** the preference is persisted and the next card appears.

#### Scenario: Agents choose their board

- **WHEN** the operator answers Allow agents to choose on the routing card
- **THEN** `board.mode` is saved as `project` and `board.allow_override` as true
- **AND** the next card is the wake card, not the override card.

#### Scenario: Fixed routing still asks about overrides

- **WHEN** the operator answers Per repo or Per session on the routing card
- **THEN** the override card appears next.

#### Scenario: Decide about the desktop pane

- **WHEN** the operator reaches the desktop pane card
- **THEN** both options are presented as fine answers with no recommendation and no reason line, opening in their own browser is labelled the default, and the choice is saved to `setup.desktop_pane`, defaulting to off.

#### Scenario: A 1.0 kinds card is open at upgrade

- **WHEN** the board was waiting on the retired item kinds card and the operator answers it
- **THEN** the walkthrough continues with the wake card and the answer is not applied.

### Requirement: Local and proxied origins

The address decision SHALL offer only Lazy localhost (`http://takk.localhost:7337`) and Sexy domain (`https://takk.board`). The Sexy domain option SHALL keep `https://takk.board` visible, set apart from the sentence that follows it, and say that it requires setting up puma-dev, which takes a few minutes, but makes the board easy to find in the browser. Choosing the domain SHALL write the listener port to the user-owned puma-dev mapping and post one todo for each missing prerequisite. Each todo SHALL show its exact command on its own copyable line. The system SHALL poll each prerequisite independently and automatically resolve its todo when the check passes. The next preference card SHALL appear while the address setup is pending. The server SHALL never execute sudo or edit system resolvers or launch agents. After all prerequisite checks pass and the HTTPS health endpoint confirms the current listener, the system SHALL post an FYI linking to `https://takk.board` and activate the preferred address for links and the plugin. The plugin's board pane SHALL show its configured origin as a browser entry address. Browser origin and cookie checks SHALL continue to support the loopback address and both local hostnames.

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

The walkthrough SHALL show an action titled “Open Claude and ask it to add something to your board.” and offer a copyable example prompt. The system SHALL resolve the action and post the “You're set up” FYI when an agent posts a real item after the action appears. The action SHALL appear when the theme action closes. If an agent has already posted by then, the walkthrough SHALL skip the action and post the FYI. Demo and system posts SHALL never count.

#### Scenario: Claude posts the first real item

- **WHEN** an agent posts an item after the first-post action appears
- **THEN** the first-post action resolves and the “You're set up” FYI appears.

### Requirement: Offer persistent service in preferences

On macOS, when a local board is eligible to install a LaunchAgent, onboarding SHALL offer to keep the board running after login after the desktop pane preference. The decision SHALL recommend Yes. Selecting Yes SHALL use the CLI service installation path after the answer commits. Selecting No SHALL leave the detached server running and continue the walkthrough.

#### Scenario: Keep the board running

- **WHEN** the operator answers Yes to the login service preference
- **THEN** the board records the answer and hands off to the launchd-managed server using the same data directory.

#### Scenario: Keep using the detached board

- **WHEN** the operator declines or the platform does not support the LaunchAgent
- **THEN** onboarding continues to the theme action without installing a service.

### Requirement: Onboarding and Settings share preferences

Onboarding SHALL obtain choice metadata and apply shared preferences using the same setting definitions as the Settings page where applicable.

#### Scenario: Set up the domain after onboarding

- **WHEN** the owner switches from Lazy localhost to Sexy domain in Settings
- **THEN** the server starts the existing puma-dev checks and posts the required setup todos on the setup board
- **AND** the domain becomes the review origin once the HTTPS probe confirms the running server
- **AND** Settings offers the existing one-click review handoff to the verified domain

### Requirement: Archive Getting started when finished

When the walkthrough is complete and the human closes the last open card on the Getting started board, the service SHALL archive that board and record a board event. The walkthrough is complete when the first-post action has closed and the “You're set up” FYI has been posted. Open domain setup todos SHALL keep the board active. The demo board and the Getting started board SHALL otherwise be ordinary archivable boards.

#### Scenario: Human reads the completion FYI

- **WHEN** the first-post action has closed and the human dismisses the “You're set up” FYI
- **THEN** the Getting started board is archived

### Requirement: Try a different theme

After the last preference card, the walkthrough SHALL show an action titled “Open Settings and try a different theme.” The system SHALL record the saved theme at the moment it posts the card, resolve the card when the saved theme differs, and then post the first-post action. The human SHALL also be able to mark this card done, which posts the same action; no other onboarding action is completable by the human.

#### Scenario: The theme changes

- **WHEN** the owner saves a different theme in Settings while the card is open
- **THEN** the card resolves and the first-post action appears.

#### Scenario: The theme changes as soon as the card appears

- **WHEN** the owner saves a different theme before the system next checks on the walkthrough
- **THEN** the card resolves and the first-post action appears.

#### Scenario: A card from an earlier release has no recorded theme

- **WHEN** an open theme card has no recorded theme after an upgrade
- **THEN** the system records the saved theme on its next check, and a later theme change resolves the card.

#### Scenario: The human skips the theme

- **WHEN** the human marks the theme card done without changing the theme
- **THEN** the card resolves and the first-post action appears.

#### Scenario: The theme is unchanged

- **WHEN** the card is open and the saved theme has not changed
- **THEN** the card stays open and the first-post action does not appear.

