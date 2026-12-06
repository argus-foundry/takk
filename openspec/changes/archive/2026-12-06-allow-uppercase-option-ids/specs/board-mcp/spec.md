## MODIFIED Requirements

### Requirement: Decision options shape and errors

The `board_post` and `board_update` tool descriptions, the `board_kinds` catalog (a hint on the decision kind's options field) and the server instructions SHALL give the exact shape of a decision's options: `fields.options` is an object `{options: [{id, label, summary, upside, downside}], recommended, reason}` with 2 to 4 options, ids of up to 40 ASCII letters (either case), digits and hyphens that start with a letter or digit and are not `other` in any case, a required label, and `recommended` naming one id exactly, with a short example. Ids SHALL be stored and matched exactly as posted. The MCP tools SHALL accept and normalize the obvious variants before validation: `fields.options` as an array (of option objects or plain strings) with `fields.recommended` and `fields.reason` beside it, entries that use `description`, `pros` or `cons`, entries without an id (made from the label) and a recommendation named by its label. An explicit null on update SHALL still clear the options. A rejected options value SHALL be explained by naming the exact property and the expected shape, such as `fields.options.options[1].label is required`. The bundled board-usage skill's decision example SHALL post as written.

#### Scenario: A decision built from the documented shape

- **WHEN** an agent posts the decision example from the board-usage skill
- **THEN** the post succeeds with two options and the stated recommendation

#### Scenario: A flat array is normalized

- **WHEN** an agent posts `fields.options` as an array of labels or `{label, description}` objects with `fields.recommended` and `fields.reason` beside it
- **THEN** the post succeeds with ids made from the labels and the recommendation and reason inside `fields.options`

#### Scenario: A malformed option is named

- **WHEN** an option has no label
- **THEN** the error says `fields.options.options[1].label is required` and states the expected shape

#### Scenario: Single uppercase letter ids

- **WHEN** an agent posts a decision with option ids `A` and `B`, `recommended` `A` and a reason
- **THEN** the post succeeds with the ids unchanged
- **AND** the human can answer with `B`

#### Scenario: The reserved id is refused in any case

- **WHEN** an option has the id `Other`
- **THEN** the error names `fields.options.options[0].id` and the rule

#### Scenario: An alternate note needs a recommendation

- **WHEN** a decision sets `require_alternate_note` without `recommended`
- **THEN** the error says `fields.options.require_alternate_note needs fields.options.recommended`

