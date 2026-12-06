## ADDED Requirements

### Requirement: A first post succeeds or says exactly what to change

A blocking action that carries a trigger SHALL post: the trigger is descriptive, the action does not wait for it, and the human is told now. A trigger on any other action or todo SHALL still mark it as waiting for that condition. Every rejection of a post or update SHALL name the field and the expected shape, such as `fields.blocking is required for kind action: true or false`, `unknown field severity: kind fyi takes no fields` or `subject is required: one line of text, at most 240 bytes`; the bare `invalid board operation` SHALL NOT be the whole message. Setting `fields.trigger_pending` to true on a blocking action SHALL be rejected with a message that says to set `fields.blocking` to false or leave `trigger_pending` out.

#### Scenario: A blocking action with a trigger

- **WHEN** an agent posts an action with `fields: {"blocking": true, "trigger": "Demo only"}`
- **THEN** the post succeeds, keeps the trigger text, is not marked as waiting, and needs the human's attention now

#### Scenario: A non-blocking action with a trigger

- **WHEN** an agent posts an action with `blocking: false` and a trigger
- **THEN** the item waits for the trigger

#### Scenario: A rejection names the field

- **WHEN** a post omits `fields.blocking` on an action
- **THEN** the error says `fields.blocking` is required and that it must be true or false
