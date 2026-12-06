## ADDED Requirements

### Requirement: Posting guidance prevents unparseable calls

The server instructions, the `board_post` description and the bundled board-usage skill SHALL tell agents to keep every string value plain, with no double quote inside a subject, body or option text (single or curly quotes instead), because one unescaped double quote makes the whole tool call unparseable in the client before it reaches the server and nothing is posted. They SHALL also say how to set an action's `blocking`, `command` and `trigger` fields.

#### Scenario: The guidance reaches a new session

- **WHEN** a session starts and lists the tools
- **THEN** the instructions and the `board_post` description both warn against double quotes inside string values and describe `fields.blocking`
