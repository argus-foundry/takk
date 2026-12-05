## ADDED Requirements

### Requirement: Archive Getting started when finished

When the walkthrough is complete and the human closes the last open card on the Getting started board, the service SHALL archive that board and record a board event. Open domain setup todos SHALL keep the board active. The demo board and the Getting started board SHALL otherwise be ordinary archivable boards.

#### Scenario: Human reads the completion FYI

- **WHEN** an agent's first post has completed the walkthrough and the human dismisses the completion FYI
- **THEN** the Getting started board is archived
