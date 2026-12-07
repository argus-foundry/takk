# board-hint Specification

## Purpose
Remind an agent of the board on turns the person did not start, so a question or report does not go unseen in chat.
## Requirements
### Requirement: Hint on unattended turns

When a turn starts that the person did not start, the Claude Code mod SHALL be able to attach context saying to consider using the board if it makes sense, with a short reason. The hint SHALL NOT block, drop or rewrite the prompt. The mod SHALL attach nothing to a prompt a person or their host sent, to a delivery into a running turn, when the plugin is disabled, or when the transcript cannot be read.

#### Scenario: A background task wakes the session

- **WHEN** a task notification starts a turn and a trigger applies
- **THEN** the prompt enters unchanged with the hint and its reason as added context

#### Scenario: The person sends the prompt

- **WHEN** the person submits a prompt
- **THEN** no hint is attached

### Requirement: Tell the person's messages from automated ones

Detection SHALL rest on the transcript's provenance. Messages the person typed or queued, including during a running turn, local commands, shell input, interrupts, rejected tool calls and answered questions SHALL count as the person speaking. Task notifications, plugin, peer, scheduled and automatic continuation prompts SHALL not, and neither SHALL a question that timed out unanswered, a compaction summary or a subagent's rows.

#### Scenario: A question times out

- **WHEN** an AskUserQuestion call resolves because the person was idle
- **THEN** it counts as unanswered

### Requirement: Unanswered question trigger

The mod SHALL hint when the agent's last reply asked the person something, through AskUserQuestion or by ending its final text with a question mark, and the person has said nothing since.

#### Scenario: Question with no reply

- **WHEN** the last reply ends with a question and an automated turn starts
- **THEN** the hint says the question got no reply

#### Scenario: Human answered

- **WHEN** the person replied after the question and an automated turn starts
- **THEN** no hint is attached

### Requirement: Away streak trigger

The mod SHALL hint when the starting turn is at least the Nth consecutive turn with no message from the person and their last message is more than M minutes old, with N from `hint.turns` (default 3) and M from `hint.away_minutes` (default 5). It SHALL NOT repeat this trigger once any hint has been given since the person's last message.

#### Scenario: The person is away

- **WHEN** the third automated turn in a row starts 10 minutes after the person's last message
- **THEN** the hint says how many turns passed without a message
- **AND** the fourth turn gets no away hint

#### Scenario: Rapid automated turns while the person was active

- **WHEN** many automated turns start 1 minute after the person's last message
- **THEN** no away hint is attached

### Requirement: Respect an earlier post

The mod SHALL attach no hint when the agent has successfully posted or updated a board item since the person's last message.

#### Scenario: Already on the board

- **WHEN** the agent posted an item and then ended its reply with a question
- **THEN** the next automated turn gets no hint

### Requirement: Tunable and logged

`hint.turns` (at least 1) and `hint.away_minutes` (at least 0) SHALL be settings saved in the configuration file. Each hint SHALL be logged with its trigger, session, turn count and minutes away, to the data directory's `server.log` when it exists and to the debug log. The log SHALL contain no message text.

#### Scenario: A hint fires

- **WHEN** a hint is attached
- **THEN** one line naming the trigger and session is logged

