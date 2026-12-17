## MODIFIED Requirements

### Requirement: Item edit comparison resources

Item PATCH SHALL accept optional `change_note` and the explicit `reopen_answered` flag from the shared update contract. Scoped item reads and board snapshots SHALL indicate whether a latest authored comparison exists whether it is pending for an unread item, and whether the latest edit came after the human had seen the item (`change_after_read`). A dedicated item comparison resource SHALL return the latest change record when present under the same visibility rules as the item itself. The comparison SHALL report whether it is pending and whether the edit reopened an answered decision. Item reads and board snapshots SHALL include `prior_answer` on a reopened decision until it closes again, carrying the earlier answer's action ID, the revision it answered when known, its choice and choice label, its note, who answered, when, and a stale flag. If a note is invalid, the update error SHALL identify `change_note` and the accepted shape.

#### Scenario: Inspect a previous version

- **WHEN** an authorized caller retrieves the comparison for an item that has been materially edited
- **THEN** it receives the previous and resulting authored content, their revisions, and the change note when supplied

#### Scenario: Historical content follows item access

- **WHEN** a caller without access to an item requests its comparison
- **THEN** the request is refused using the same visibility behavior as an item read

#### Scenario: An item has no recorded edit

- **WHEN** a caller reads an item whose latest authored comparison has never been recorded, including a legacy item
- **THEN** the item is returned without a change indicator or fabricated comparison
- **AND** a request for its comparison reports that none exists
