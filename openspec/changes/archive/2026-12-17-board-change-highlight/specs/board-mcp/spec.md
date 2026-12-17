## ADDED Requirements

### Requirement: Explain authored item edits

`board_update` SHALL accept optional `change_note` and `reopen_answered` with the same validation and semantics as REST item PATCH. Its tool description SHALL prompt authors to explain what changed and why when materially editing a human-facing item, especially a decision under review or already answered. The description SHALL explain when to request reopening and that the prior answer is preserved as history.

#### Scenario: Update an open decision

- **WHEN** an agent calls `board_update` with a valid content edit and a change note
- **THEN** both are recorded for review through the shared item update operation

#### Scenario: Existing callers omit both fields

- **WHEN** an existing caller updates an open item with its current request shape
- **THEN** the service accepts the edit under the same access and validation rules
