## ADDED Requirements

### Requirement: Send a todo back

The latest todo preset SHALL let a human send an open todo back with a reason, under the same rules as an action: at least one of a non-whitespace note, an annotation or a reply image, no first-run setup todos, no agents or integrations, and a retry with the same action ID returns the same receipt. The todo SHALL stay unresolved in a `returned` state with the reason recorded, counted as `returned` and not as open, deferred or ready, not attention-unread and not deferrable. Sending it back SHALL clear a deferral. A started todo SHALL NOT be sent back.

From `returned`, a human SHALL be able to mark it done, drop it, start it or comment on it. Starting it SHALL remove the sent-back record and leave the todo started. Agents and integrations SHALL be able to mark it done or dropped as they can an open todo, and an agent that authored or is assigned it, an integration or an administrator SHALL be able to dismiss it silently. An authored edit that changes it SHALL return it to open and unread, as for an action.

#### Scenario: A person sends a todo back

- **WHEN** a human sends an open todo back with a note
- **THEN** it is unresolved in `returned` with that reason, was not started and counts only as returned

#### Scenario: The agent rewrites it

- **WHEN** the authoring agent edits a sent-back todo
- **THEN** it is open and unread again without the sent-back record

#### Scenario: The person says to go ahead after all

- **WHEN** a human starts a sent-back todo
- **THEN** it is started and no longer sent back

#### Scenario: The agent withdraws it

- **WHEN** the authoring agent dismisses a sent-back todo
- **THEN** it closes as dismissed, not done, and no notice is created

#### Scenario: A started todo

- **WHEN** a human tries to send back a started todo
- **THEN** the request is rejected and the todo stays started

### Requirement: Open todos gain send back

Opening an existing database SHALL move every unresolved built-in todo pinned to an earlier version to the latest version without changing its revision, content, state or read state. Resolved todos SHALL keep their version. An unresolved earlier-version todo imported later SHALL be stored at the latest version.

#### Scenario: A todo posted before the upgrade

- **WHEN** a database holding an open earlier-version todo is opened
- **THEN** the todo can be sent back and keeps its revision

## MODIFIED Requirements

### Requirement: Preset transitions

Decision SHALL support free-text or structured answers, including a required note for an alternate choice when configured, and non-resolving comments. Its latest version SHALL also support dismissal, with a notice for human dismissal. An agent SHALL be able to dismiss only decisions they authored or are assigned. FYI SHALL support read, comment and silent dismiss. Action SHALL support defer, done and, in its latest version, send back. Todo SHALL support readiness or trigger metadata, human start, done or dropped and, in its latest version, send back. Started todos SHALL remain open. In the latest preset, administrators, integrations and agents who authored the item or are assigned to it SHALL be able to resolve a started todo. Command and trigger fields SHALL be descriptive.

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
