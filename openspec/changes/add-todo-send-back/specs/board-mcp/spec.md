## ADDED Requirements

### Requirement: Tell agents what a sent-back todo means

The server instructions and tool descriptions SHALL say that todos as well as actions can be sent back, and that a sent-back item was not done, its reason is on the item and its receipt, and the agent rewrites it, replaces it or resolves it, and never treats it as done. For a sent-back todo they SHALL say it was not started.

#### Scenario: An agent starts a session

- **WHEN** an agent reads the server instructions
- **THEN** they explain how to handle a sent-back action or todo
