## MODIFIED Requirements

### Requirement: Sequential preferences

The system SHALL present address, default board routing (project, session, named), board override, enabled and custom item kinds, idle Claude wake, and whether to open the board in the Claude desktop app's browser pane in that order. The desktop pane card SHALL state plainly that Claude can operate the board as the human in that pane, SHALL apply only to the Claude desktop app, and SHALL recommend leaving it off. Each card SHALL explain the setting, identify its current default and recommend an option. The next decision SHALL appear after the last answer. The system SHALL persist preferences to config.toml and apply settings live where possible.

#### Scenario: Answer a preference

- **WHEN** the operator submits a valid choice
- **THEN** the preference is persisted and the next card appears.

#### Scenario: Decide about the desktop pane

- **WHEN** the operator reaches the desktop pane card
- **THEN** the card explains the risk, recommends opening the board in their own browser, and saves the choice to `setup.desktop_pane`, defaulting to off

### Requirement: Offer persistent service in preferences

On macOS, when a local board is eligible to install a LaunchAgent, onboarding SHALL offer to keep the board running after login after the desktop pane preference. The decision SHALL recommend Yes. Selecting Yes SHALL use the CLI service installation path after the answer commits. Selecting No SHALL leave the detached server running and continue the walkthrough.

#### Scenario: Keep the board running

- **WHEN** the operator answers Yes to the login service preference
- **THEN** the board records the answer and hands off to the launchd-managed server using the same data directory.

#### Scenario: Keep using the detached board

- **WHEN** the operator declines or the platform does not support the LaunchAgent
- **THEN** onboarding continues to the first-post action without installing a service.
