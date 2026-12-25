# board-mcp Specification

## Purpose

Define the board tools, transport and credential setup that agent sessions use to post work and retrieve feedback.
## Requirements
### Requirement: Brand-free board tools

The MCP server SHALL provide `board_post`, `board_list`, `board_update` and `board_resolve` using the same authorization, validation and persistence operations as REST. It SHALL support default board resolution, listing and creation of authorized boards, explicit board selection, supported transitions and retrieval of current and resolved items.

Tool inputs SHALL follow these signatures. Brackets denote optional arguments.

| Tool | Arguments |
| --- | --- |
| `board_post` | `kind, subject, body [, board_id, fields, assignee, actor]` |
| `board_list` | `[board_id, kind, state, include_closed, include_deferred, after_id, limit]` |
| `board_update` | `item_id, expected_revision [, subject, body, fields, actor]` |
| `board_resolve` | `board_id, item_id, expected_revision, action_id, action [, choice, note, annotations, actor]` |
| `board_list_boards` | `[after_id, limit]` |
| `board_create` | `name [, select_for_session]` |
| `board_select` | `board_id` (zero clears the selection) |
| `board_kinds` | `[board_id]` |
| `board_answers` | `board_id [, cursor, limit, wait_seconds]` |
| `board_acknowledge` | `board_id, notice_ids` |
| `board_receipt` | `board_id, action_id [, principal_id]` |

Item edits SHALL use the pinned kind and revision. The `fields` object SHALL use the discovered kind schema. Omitted fields SHALL be preserved in a patch. Explicit JSON null SHALL remove a field when permitted by the kind.

#### Scenario: An item crosses surfaces

- **WHEN** An agent posts via MCP and a human answers through Decide
- **THEN** The agent can recover the persisted answer and outcome through MCP

#### Scenario: An agent lacks a transition grant

- **WHEN** The agent invokes `board_resolve` on an item that requires a human answer
- **THEN** The service rejects it under the same rules as REST

### Requirement: Kind discovery and inbox tools

MCP SHALL expose the enabled kind catalog and current usage guidance for an accessible board. MCP SHALL let a registered recipient poll its durable inbox, recover full feedback and explicitly acknowledge handled entries. Agent-facing tool names, instructions and payloads SHALL use the generic board vocabulary.

#### Scenario: A skill encounters a custom kind

- **WHEN** An agent discovers kinds before selecting one for a post
- **THEN** It sees the enabled custom kind and its author-provided purpose

#### Scenario: A poll is interrupted

- **WHEN** An agent disconnects after receiving feedback and before acknowledging it
- **THEN** The same notice remains available when the agent reconnects

### Requirement: Local MCP transports

The daemon SHALL expose authenticated Streamable HTTP at `/mcp` on the shared loopback listener. The `mcp` subcommand SHALL expose the same tool definitions over stdio and forward tool calls to the running daemon. Explicit bearer credentials SHALL take precedence in this order: the product-prefixed `TOKEN` environment variable, the file named by the product-prefixed `TOKEN_FILE` variable, and the existing token file for the current directory's project. Setup errors SHALL be returned by tool calls. The installed plugin SHALL find the CLI after checkout quickstart from any working directory without environment overrides.

#### Scenario: A stdio agent posts an item

- **WHEN** A stdio client forwards an authorized post and an HTTP client lists that board
- **THEN** Both clients see the same persisted item and authorization rules

#### Scenario: The daemon starts after MCP

- **WHEN** The daemon is stopped when the stdio client connects
- **THEN** Tool discovery succeeds and a tool call directs the agent to run `./start.sh` or the quickstart skill
- **AND** A later call in the same stdio session can succeed after the daemon starts

#### Scenario: A plugin runs outside the checkout

- **WHEN** The installed plugin launches MCP from a different directory after checkout quickstart
- **THEN** It finds the built CLI even if that CLI is outside PATH

### Requirement: Local agent credential bootstrap

The `init` subcommand SHALL register an agent principal for a project and write a new scoped credential for it to a private file under the data directory, without printing the secret or placing it in any tracked file. The project name SHALL default to the current directory's base name reduced to a valid identifier, and an explicit project flag SHALL override it. An explicit non-default session SHALL have its own registered principal and private token file, which clients select through the token-file variable. Running `init` again for the same project and session SHALL issue a replacement credential without changing the principal's registration or revoking another session's credential. Token files SHALL be readable only by the current user.

#### Scenario: A project gets a credential

- **WHEN** An operator runs `init` for a project in a clean data directory
- **THEN** A mode 0600 token file for that project exists, the agent principal can resolve its project board, and the secret was not printed

#### Scenario: A stdio proxy finds the project file

- **WHEN** The proxy starts in that project's directory with no token variable set
- **THEN** It authenticates with the project token file

#### Scenario: Two sessions share a project board

- **WHEN** Two agents from one project launch with distinct session credentials and a human answers an item posted by one session
- **THEN** Only the posting session receives its notice and can acknowledge it, and rotating either credential leaves the other session active

### Requirement: Automatic local project credential

For a working directory without an explicit or project credential, the stdio proxy SHALL register, as the session starts rather than at the first tool call, and reuse the default project agent in the verified loopback daemon's local database. It SHALL store the credential in a mode 0600 file under the user data directory. The project identifier SHALL use the same directory naming convention as `init` when possible and a stable directory-specific identifier for unusable basenames. Registration at start SHALL be fail-soft: while the daemon is not reachable the proxy SHALL retry about once a second for two minutes, any other failure SHALL end the attempt without failing the session, and the first tool call SHALL register as before. Every project directory where a session starts therefore gets a credential. If a registered quickstart reviewer is available, the new project's active board SHALL use the existing local review membership rules.

#### Scenario: An uninitialized project can post

- **WHEN** Quickstart has been run and a stdio client starts in an uninitialized project with no environment credential
- **THEN** Its post succeeds on the working directory's project board
- **AND** The project credential is stored privately outside the working directory

#### Scenario: An initialized session keeps its scope

- **WHEN** A client starts with an existing default project token or a named session credential
- **THEN** It uses that credential and its existing project and inbox

#### Scenario: Registration at session start

- **WHEN** a stdio client starts in a project with no credential while the daemon is running
- **THEN** the project credential is registered and stored before any tool call, and the plugin band shows the board within about a second

### Requirement: User consent for board tool approval

Claude quickstart and checkout quickstart that installs the Claude plugin SHALL offer the user a one-time choice to approve calls to the board MCP server, with Yes as the default interactive choice. A headless run SHALL wait for explicit consent before changing user permissions. Approval SHALL merge only the installed board server's allow rule into the Claude Code user settings while preserving other settings. Declining SHALL be remembered. Repeating setup SHALL preserve the decision and SHALL NOT duplicate rules. Checkout uninstall SHALL remove only the exact allow rule added by this setup. Board usage guidance SHALL direct agents to use MCP for board operations.

#### Scenario: The user accepts the offer

- **WHEN** The user accepts the approval in Claude or checkout quickstart
- **THEN** Claude Code user settings allow the plugin's MCP tools across projects
- **AND** Other permission entries and settings are preserved

#### Scenario: The user declines the offer

- **WHEN** The user declines and later repeats quickstart
- **THEN** The settings remain untouched and the installer skips the offer

#### Scenario: Checkout uninstall cleans up its rule

- **WHEN** The user runs checkout uninstall
- **THEN** The installer removes its own rule and preserves rules that the user configured independently

### Requirement: Kind guidance in server instructions

The MCP server SHALL return instructions when a client initializes. The instructions SHALL contain the core board-usage rules followed by every kind in the effective default list, each with its label, key and current guidance. They SHALL state that they were fixed when the session started and tell the agent to call `board_kinds` if unsure because the list may have changed. The stdio transport SHALL return the daemon's instructions when a credential already exists, or the core rules alone when no credential exists or the daemon is not reachable. Initializing a stdio session SHALL register the project credential when the daemon is reachable, so the instructions come from the daemon; when it cannot, the core rules alone are returned. Instructions SHALL use the generic board vocabulary. The bundled board-usage skill SHALL defer to the instructions and `board_kinds` and present the built-in kinds only as examples.

#### Scenario: A new session sees edited guidance

- **WHEN** the owner edits a kind's guidance in Settings and an agent then starts a new MCP session
- **THEN** the initialize result's instructions contain the edited guidance

#### Scenario: A turned-off kind leaves the instructions

- **WHEN** the owner turns a kind off and an agent then starts a new MCP session
- **THEN** the instructions do not list that kind

#### Scenario: The daemon is not running

- **WHEN** a stdio client initializes while the daemon is unreachable or before the project has a credential
- **THEN** initialization succeeds with the core rules and the instruction to call `board_kinds`
- **AND** no credential is registered while the daemon is unreachable, and registration is retried in the background and on the first tool call

### Requirement: Plugin opt-out

The product-prefixed `PLUGIN_DISABLED` environment variable, set to `1`, `true` or `yes` in any case, SHALL turn the Claude Code plugin off for that session. The `mcp` subcommand SHALL then connect over stdio, expose no tools and return instructions saying the board plugin is disabled in this environment, without reading a credential or contacting the daemon. The plugin's band SHALL render nothing, and its hooks SHALL make no HTTP calls, register no command and start no timer or service. Any other value SHALL leave the plugin on.

#### Scenario: A host disables the plugin for its sessions

- **WHEN** A Claude Code session starts with the opt-out variable set to `true`
- **THEN** The band renders nothing and the mod makes no HTTP calls
- **AND** The MCP server lists no tools and its instructions say the board plugin is disabled

#### Scenario: The variable is unset or false

- **WHEN** The opt-out variable is unset or set to `0`
- **THEN** The plugin behaves as before

### Requirement: Loopback MCP address and accurate refusals

The stdio proxy SHALL send MCP requests to the server's loopback address even when the browser domain is active. When the server refuses a request with 401, the tool error SHALL say that the running server does not accept this project's credential and SHALL name the one fix. When it refuses with 403, the tool error SHALL include the server's stated reason and SHALL say the credential was not the problem. Neither error SHALL tell the user to start a server that is running. After a 401, the proxy SHALL read the project's token file again and retry the call once when the secret changed, and SHALL register the project again and retry once when this proxy process created the refused credential. A credential that this process did not create SHALL NOT be replaced automatically.

#### Scenario: A project starts with the browser domain active

- **WHEN** the browser domain is active and a stdio client starts in a project that has never used the board
- **THEN** its first board tool call registers the project and succeeds against the loopback address

#### Scenario: The server refuses the Host header

- **WHEN** the server answers 403 with a stated reason
- **THEN** the tool error includes that reason and says the credential was not the problem

#### Scenario: The credential was rotated after the call read it

- **WHEN** another process replaces the project's token file and the server refuses the earlier secret
- **THEN** the proxy retries once with the new secret and the call succeeds

#### Scenario: The server does not accept a credential from elsewhere

- **WHEN** the server answers 401 for a credential this proxy process did not create and the file is unchanged
- **THEN** the tool error says the running server does not accept the credential and names the fix, and no new credential is registered

### Requirement: Unarchive board tool

The MCP server SHALL provide `board_unarchive` with argument `board_id`, using the same service operation as REST, and return the board. `board_list_boards` SHALL include archived boards marked `archived: true`. No MCP tool SHALL archive a board.

#### Scenario: Agent restores an archived board

- **WHEN** an agent lists boards, finds one marked archived and calls `board_unarchive`
- **THEN** the board is returned with `archived: false` and Decide shows it again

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

### Requirement: Posting guidance prevents unparseable calls

The server instructions, the `board_post` description and the bundled board-usage skill SHALL tell agents to keep every string value plain, with no double quote inside a subject, body or option text (single or curly quotes instead), because one unescaped double quote makes the whole tool call unparseable in the client before it reaches the server and nothing is posted. They SHALL also say how to set an action's `blocking`, `command` and `trigger` fields.

#### Scenario: The guidance reaches a new session

- **WHEN** a session starts and lists the tools
- **THEN** the instructions and the `board_post` description both warn against double quotes inside string values and describe `fields.blocking`

### Requirement: Stdio replies survive end of input

When standard input ends, the `mcp` subcommand SHALL write the reply to every request it has already read before it exits, waiting at most five seconds for replies still being prepared.

#### Scenario: A single piped request

- **WHEN** a client writes one `initialize` request and closes standard input
- **THEN** the reply is written to standard output and the process exits successfully.

### Requirement: Explain authored item edits

`board_update` SHALL accept optional `change_note` and `reopen_answered` with the same validation and semantics as REST item PATCH. Its tool description SHALL prompt authors to explain what changed and why when materially editing a human-facing item, especially a decision under review or already answered. The description SHALL explain when to request reopening and that the prior answer is preserved as history.

#### Scenario: Update an open decision

- **WHEN** an agent calls `board_update` with a valid content edit and a change note
- **THEN** both are recorded for review through the shared item update operation

#### Scenario: Existing callers omit both fields

- **WHEN** an existing caller updates an open item with its current request shape
- **THEN** the service accepts the edit under the same access and validation rules

### Requirement: Redact a previous version through board update

`board_update` SHALL accept optional boolean `redact_previous` under the same author authorization and revision checks as REST. The tool description SHALL explain that the flag removes the stored comparison and its covered historical copies and can accompany the edit that removes sensitive content or be sent by itself. Redaction alone SHALL be accepted without content fields. Existing calls that omit the flag SHALL keep their current behavior.

#### Scenario: An author redacts after making an edit

- **WHEN** the author calls `board_update` with the item ID, current expected revision and `redact_previous: true`
- **THEN** the service clears comparison content and returns the current item with redaction metadata

### Requirement: Fetch receipt attachments as MCP images

`board_receipt` SHALL return live image descriptors containing the attachment ID, verified MIME type and byte size. `board_receipt_attachment` SHALL accept `board_id`, `principal_id`, `action_id` and `attachment_id` and apply the same authorization as a receipt read. It SHALL return one native MCP image content block over both stdio and Streamable HTTP, with a long edge at most 2048 pixels and at most 3.5 MiB before base64 encoding. It SHALL return the original bytes and MIME type when both limits are met. Otherwise the service SHALL derive and cache a smaller copy encoded as JPEG or, if the derived image has transparency and fits the byte limit, PNG. The board pull guidance SHALL tell agents to retrieve relevant images before acknowledging the notice.

#### Scenario: An agent receives an image without access to the data directory

- **WHEN** an authorized agent follows the notice to its receipt and fetches an image by ID from either MCP transport
- **THEN** the client receives one image content block within the pixel and byte limits

#### Scenario: The original already fits

- **WHEN** the original is within both MCP limits
- **THEN** the image block contains its unchanged bytes and verified MIME type

#### Scenario: A caller guesses another receipt’s attachment ID

- **WHEN** an agent that can read a receipt requests an image associated with a different receipt
- **THEN** the tool yields no image bytes

### Requirement: Tell agents what a sent-back action means

The server instructions and tool descriptions SHALL say that a sent-back action was not done, that the reason is on the item and its receipt, and that the agent rewrites it, replaces it or resolves it, and never treats it as done.

#### Scenario: An agent starts a session

- **WHEN** an agent reads the server instructions
- **THEN** they explain how to handle a sent-back action

### Requirement: Tell agents what a sent-back todo means

The server instructions and tool descriptions SHALL say that todos as well as actions can be sent back, and that a sent-back item was not done, its reason is on the item and its receipt, and the agent rewrites it, replaces it or resolves it, and never treats it as done. For a sent-back todo they SHALL say it was not started.

#### Scenario: An agent starts a session

- **WHEN** an agent reads the server instructions
- **THEN** they explain how to handle a sent-back action or todo

