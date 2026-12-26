## ADDED Requirements

### Requirement: Say that a todo was sent back

The notice for a sent-back todo SHALL follow the action send back notice, and SHALL name the item as a todo that was not started and not done.

#### Scenario: The agent reads the notice

- **WHEN** a human sends a todo back with a note
- **THEN** the pending notice has result `sent_back`, says the todo was not done and includes the note
