## ADDED Requirements

### Requirement: Host task boards

The module SHALL accept an optional host task-board configuration with a task kind and a board external-key prefix, and SHALL render both into the Decide page. The kind SHALL be a namespaced custom kind key. The prefix SHALL be 1 to 64 printable non-space ASCII characters and SHALL NOT end with a digit. Opening an embedded instance with an empty or invalid kind or prefix SHALL fail with an invalid-input error that names the field. Without the configuration, the Decide page SHALL carry no task-board settings.

#### Scenario: Host configures task boards

- **WHEN** a host opens an embedded instance with a valid task kind and external-key prefix
- **THEN** the Decide page carries that kind and prefix

#### Scenario: Host omits task boards

- **WHEN** a host opens an embedded instance without task boards
- **THEN** the Decide page carries an empty task kind and prefix

#### Scenario: Host passes an invalid task-board configuration

- **WHEN** a host opens an embedded instance with an empty or built-in kind, or an empty, too long, space-containing or digit-ending prefix
- **THEN** opening fails with an invalid-input error that names the field and no instance is returned
