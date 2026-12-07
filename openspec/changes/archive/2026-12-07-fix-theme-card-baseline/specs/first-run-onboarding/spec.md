## MODIFIED Requirements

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
