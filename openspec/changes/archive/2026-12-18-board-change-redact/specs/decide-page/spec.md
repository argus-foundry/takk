## MODIFIED Requirements

### Requirement: Show what changed on an item

An unread item card with a pending, unredacted authored comparison SHALL show a Changed badge, the latest edit's note when present, and a comparison that identifies changed fields, added and removed body lines, and added, removed, reordered or edited decision options. Additions and removals SHALL be distinguishable using text as well as color. Reviewers with permission SHALL be able to mark the open item read at its current revision. The latest previous version SHALL remain available after acknowledgment and when the item is shown in closed history unless explicitly redacted. A card SHALL show a comparison only for an edit made after the human had seen the item, or after the human queued a draft response. Task rows in the task list SHALL NOT show the badge or comparison.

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

## ADDED Requirements

### Requirement: Redact a previous version in Decide

Decide SHALL offer an authorized human a “Redact previous version” action on item cards with an existing comparison, including closed history and items whose comparison is normally hidden. The action SHALL identify the irreversible removal of the previous version and stored copies and require confirmation. A redacted comparison SHALL display “Previous version redacted” where the comparison would otherwise be shown. When Decide observes a redaction through the mutation response or a subsequent refresh, it SHALL discard cached and rendered redacted comparison content and disregard late responses for the discarded comparison. It SHALL remove source quotes and surrounding text from any active, stale or recovered draft annotations covered by the redaction, including persisted recovery data, and preserve separately typed notes or comments and existing draft review requirements.

#### Scenario: A human redacts from closed history

- **WHEN** an authorized human confirms redaction on a closed item with a previous version
- **THEN** the previous version is replaced by the redacted status and the card continues to show the current outcome

#### Scenario: A redaction overtakes an open comparison

- **WHEN** another session redacts a comparison currently displayed or loading in Decide
- **THEN** the invalidation refresh removes its text and shows the redacted status
- **AND** a late comparison response cannot restore the text after that refresh

#### Scenario: A browser resumes with a saved draft

- **WHEN** Decide restores a draft with annotations from a covered revision after refreshing item data
- **THEN** copied authored excerpts are absent from draft display, recovery and copy actions
- **AND** separately written notes and comments remain available
