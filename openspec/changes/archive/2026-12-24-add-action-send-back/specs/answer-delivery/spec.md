## ADDED Requirements

### Requirement: Say that an action was sent back

The notice for a send back SHALL use the result `sent_back` and SHALL state that the action was sent back and was not done, give the reason within the notice bounds, and say that the action waits for the agent. A later comment on a sent-back action SHALL say it is still sent back.

#### Scenario: The agent reads the notice

- **WHEN** a human sends an action back with a note
- **THEN** the pending notice has result `sent_back`, says the action was not done and includes the note
