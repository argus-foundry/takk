## MODIFIED Requirements

### Requirement: Show what changed on an item

An unread item card with a pending authored comparison SHALL show a Changed badge, the latest edit's note when present, and a comparison that identifies changed fields, added and removed body lines, and added, removed, reordered or edited decision options. Additions and removals SHALL be distinguishable using text as well as color. Reviewers with permission SHALL be able to mark the open item read at its current revision. The latest previous version SHALL remain available after acknowledgment and when the item is shown in closed history. A card SHALL show a comparison only for an edit made after the human had seen the item, or after the human queued a draft response. Task rows in the task list SHALL NOT show the badge or comparison.

#### Scenario: Open an edited item in a fresh session

- **WHEN** the human opens a board containing an unread edited item
- **THEN** the card shows Changed and the note if supplied, and the human can see which content changed without having seen the old card in that browser

#### Scenario: Review edited options

- **WHEN** an edit changes an option's label or detail while keeping its ID, replaces another option, and changes the recommendation
- **THEN** the comparison identifies the edited, removed and added options and the recommendation change

#### Scenario: Acknowledge an edit

- **WHEN** the human marks the current revision read
- **THEN** the Changed badge and default comparison clear
- **AND** the previous version and latest comparison remain available on demand

#### Scenario: An item edited before anyone read it

- **WHEN** the human opens a card whose only edit happened before they had seen it
- **THEN** the card shows the current version without a Changed badge, note or comparison

### Requirement: Distinguish draft and submitted answers after edits

When a decision is edited after the human queues a choice, Decide SHALL preserve draft feedback and require review of the current revision before the choice can be submitted. If the decision is reopened after a submitted answer, the card SHALL show “Changed after you answered” and display the historical answer as stale without preselecting a current answer.

#### Scenario: A queued choice is edited before submission

- **WHEN** a decision changes after the human selects a choice, including across a browser reload
- **THEN** the card identifies that the draft needs review, shows the edit, and preserves the draft note and recoverable annotations
- **AND** the human must reconfirm the choice or replace it if it is gone before submitting

#### Scenario: A submitted decision returns to the queue

- **WHEN** an author reopens a decision on an active board through an eligible edit after submission
- **THEN** the decision reappears in the open queue with the changes and the previous answer marked stale
- **AND** acknowledging the edit does not confirm the old answer or dismiss its stale status

## ADDED Requirements

### Requirement: Explain a disabled Submit

When the queue's Submit button is disabled, its tooltip SHALL say why: responses are sending, the session expired, an answer is being written, the session cannot respond, nothing is queued, a queued item changed and needs review, or required notes are missing.

#### Scenario: Nothing is queued

- **WHEN** the human hovers the disabled Submit button with nothing queued
- **THEN** the tooltip says nothing is queued and to choose a response on a card

#### Scenario: A queued item changed

- **WHEN** a queued decision changes after the human chose a response
- **THEN** the disabled Submit tooltip says to review the changed item and reconfirm
