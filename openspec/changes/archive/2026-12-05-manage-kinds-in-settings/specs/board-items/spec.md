## ADDED Requirements

### Requirement: Installation kind catalog

The service SHALL keep an installation-wide catalog of kinds. Each kind SHALL have one origin: built-in (decision, fyi, action and todo), created by the owner in Settings, or published by an authorized API caller (host). The catalog SHALL record whether a kind is turned off and whether a Settings kind is deleted.

A board's configured kinds SHALL be its own list or, when it has none, the default list: the configured `kinds` setting followed by every kind the owner added in Settings. Custom kinds that first-run setup created from the `kinds` setting SHALL stay in the default list only while that setting names them. A board's effective kinds SHALL be its configured kinds without turned-off or deleted kinds. Kind discovery and posting SHALL use effective kinds. Board settings reads SHALL return configured kinds. Turning a kind off SHALL apply on every board, and turning it on again SHALL restore it on every board whose configured kinds include it.

A post or re-kind to a turned-off kind SHALL be rejected as invalid input with a message that names the Settings Kinds control. A post or re-kind to a deleted kind, or a board list that names one, SHALL be rejected as invalid input.

The owner's usage guidance for a kind SHALL be its purpose. Changing the guidance of a Settings kind SHALL publish its next immutable version, and existing items SHALL keep their stored version. Built-in guidance SHALL be stored for the installation and applied to the latest built-in version; resetting it SHALL restore the default guidance. Built-in kinds SHALL NOT be deletable. Host kinds SHALL NOT be turned off, deleted or edited through Settings. Publishing a kind through the API SHALL be rejected as a conflict when the owner created that key in Settings and has not deleted it.

Settings kinds SHALL use a namespaced key and the shape of the latest FYI preset. Deleting a Settings kind SHALL remove it from every board's own list and from the `kinds` setting, and a board left without kinds SHALL use the default list. Its versions SHALL be retained so existing items still render and can be answered and closed. Turning off or deleting a kind SHALL be rejected when no published kind would remain in the effective default list. When an API caller publishes a key the owner deleted, it SHALL become a host kind that is on.

#### Scenario: A kind is turned off

- **WHEN** the owner turns off todo and an agent lists kinds and then posts a todo
- **THEN** todo is missing from the listed kinds on every board
- **AND** the post is rejected with a message that names the Settings Kinds control

#### Scenario: A kind is turned on again

- **WHEN** the owner turns todo on again
- **THEN** boards whose configured kinds include todo offer it again

#### Scenario: A Settings kind is deleted

- **WHEN** the owner deletes a Settings kind that has an open item
- **THEN** no board offers the kind and posts of it are rejected
- **AND** the open item still renders and the owner can close it

#### Scenario: Built-in and host kinds are protected

- **WHEN** the owner tries to delete a built-in kind or change a host kind
- **THEN** the service refuses and the kind is unchanged

#### Scenario: An API caller publishes over an owner's kind

- **WHEN** an API caller publishes a kind whose key the owner created in Settings
- **THEN** the service rejects it as a conflict and the owner's kind is unchanged

#### Scenario: The last kind cannot be turned off

- **WHEN** only one kind remains on in the default list and the owner turns it off
- **THEN** the service rejects the change with "At least one kind must stay on."

#### Scenario: Guidance changes

- **WHEN** the owner edits a Settings kind's guidance after an item of it was posted
- **THEN** discovery shows the new guidance as a new version
- **AND** the existing item keeps its stored version
