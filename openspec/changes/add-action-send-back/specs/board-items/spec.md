## ADDED Requirements

### Requirement: Send an action back

The latest action preset SHALL let a human send an open action back with a reason made of at least one of a non-whitespace note, an annotation or a reply image. A response without one SHALL be rejected. The action SHALL stay unresolved in a `returned` state and record who sent it back, when, and the reason. It SHALL NOT be resolved or read as done. First-run setup actions SHALL NOT be sent back. A repeated action ID with the same request SHALL return the same receipt and change nothing. Agents and integrations SHALL NOT send actions back.

While sent back, the item SHALL NOT be attention-unread and SHALL be counted as `returned`, not as open, deferred or ready. A human comment SHALL leave it sent back. A human SHALL be able to mark it done. An assigned agent, integration or administrator SHALL be able to resolve it as done. An agent that authored or is assigned it, an integration or an administrator SHALL be able to dismiss it silently.

A sent-back action SHALL NOT be deferrable, so it stays in the agent's list. Sending back again SHALL NOT leave an earlier edit unread. Every human who can read the item SHALL be able to see the images in its current reason.

An authored edit that changes a sent-back action SHALL return it to open, unread and no longer deferred, remove the sent-back record and advance its revision. An identical update SHALL change nothing. An integration-only field update or a comparison redaction alone SHALL leave it sent back.

#### Scenario: A person sends an action back

- **WHEN** a human sends an open action back with a note
- **THEN** the item is unresolved in `returned` with that reason, is not attention-unread and counts only as returned

#### Scenario: No reason

- **WHEN** a send back has a blank note, no annotation and no image
- **THEN** it is rejected and the action stays open with no notice

#### Scenario: The agent rewrites it

- **WHEN** the authoring agent edits a sent-back action
- **THEN** it is open and unread again without the sent-back record

#### Scenario: The person changes their mind

- **WHEN** a human marks a sent-back action done
- **THEN** it resolves as done

#### Scenario: The agent replaces it

- **WHEN** the authoring agent dismisses a sent-back action
- **THEN** it closes as dismissed, not done, and no notice is created

### Requirement: Open actions gain send back

Opening an existing database SHALL move every unresolved built-in action pinned to version 1 to version 2 without changing its revision, content, state or read state. Resolved actions SHALL keep their version. An unresolved version 1 action imported later SHALL be stored as version 2.

#### Scenario: An action posted before the upgrade

- **WHEN** a database holding an open version 1 action is opened
- **THEN** the action can be sent back and keeps its revision

## MODIFIED Requirements

### Requirement: Preset transitions

Decision SHALL support free-text or structured answers, including a required note for an alternate choice when configured, and non-resolving comments. Its latest version SHALL also support dismissal, with a notice for human dismissal. An agent SHALL be able to dismiss only decisions they authored or are assigned. FYI SHALL support read, comment and silent dismiss. Action SHALL support defer, done and, in its latest version, send back. Todo SHALL support readiness or trigger metadata, human start and done or dropped. Started todos SHALL remain open. In the latest preset, administrators, integrations and agents who authored the item or are assigned to it SHALL be able to resolve a started todo. Command and trigger fields SHALL be descriptive.

#### Scenario: Starting a todo preserves its work

- **WHEN** A human starts a current, open todo with trigger metadata
- **THEN** It stays open with a start timestamp and the original trigger
- **AND** an authoring or assigned agent, integration or administrator can resolve it while a human cannot mark it done or dropped

#### Scenario: New preset versions are released

- **WHEN** a new decision, FYI or todo is posted after an updated preset is published
- **THEN** the new item uses the latest definition and existing items retain the transitions of their pinned version

#### Scenario: Invalid action outcome

- **WHEN** A human attempts to drop an action item
- **THEN** The transition is rejected and creates no completion notice
