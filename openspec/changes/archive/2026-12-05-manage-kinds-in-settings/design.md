## Context

Kinds are versioned definitions (`internal/board/kinds.go`). The four built-ins come from code. Custom kinds are namespaced (`namespace/name`) and stored as immutable versions in the `kinds` table. Each board either has its own list of kind keys or uses the default list from the `kinds` setting. The Settings page shows that setting as a comma-separated text field, and the standalone backend creates any custom key in it by cloning the FYI preset. MCP exposes `board_kinds`, and a static plugin skill tells agents to call it.

## Goals / non-goals

Goals: one Settings section where the owner manages every kind, its guidance and whether agents may use it; guidance that reaches every agent session without a tool call; no change for API callers that manage their own kinds and board lists.

Non-goals: editing a custom kind's fields, states or transitions in the browser; per-board toggles in Settings; pushing kind changes into running MCP sessions.

## Decisions

### D1. A catalog table records origin and owner state

Add `kind_settings(namespace, key, origin, disabled, deleted, guidance, auto_default)` keyed by namespace and key. `origin` is `builtin`, `settings` or `host`. Rows are optional for built-ins (no row means on, default guidance). `PublishKind` upserts `origin='host'`, because only API callers with the kind-authoring grant reach it. It returns a conflict for a key the owner created in Settings, so an API caller cannot change the owner's kind; after the owner deletes it, an API caller can publish the key as a host kind. Creating a kind in Settings, and the existing setup path that creates custom kinds from the `kinds` setting, insert `origin='settings'`.

The migration classifies existing custom kinds: a kind whose latest definition has the purpose the setup path writes is `settings`; every other custom kind is `host`. Setup-path kinds get `auto_default=0`, so they stay in the default list only while the `kinds` setting names them; an owner who removed one from that setting before upgrading does not see it come back. Kinds added with Add kind get `auto_default=1`.

### D2. Effective kinds are the board list filtered by the catalog

A board's configured list is its own list or, when it has none, the default list: the `kinds` setting followed by every kind added with Add kind (`auto_default=1`) that is not already in it. The effective list removes turned-off and deleted kinds. `board_kinds`, REST kind discovery and posting use the effective list. Board settings reads return the configured list, so a host that reads and writes a board's list does not lose a kind that is only turned off.

Including Settings kinds in the default list means a kind the owner adds is offered at once on every board that uses the default list, without the page writing the configuration file. Boards with their own list are unchanged; API callers add the kind to them as today.

Rejected alternative: make the default list "every built-in, Settings and host kind". That would stop hosts from limiting the default list through their startup `EnabledKinds`, which existing hosts rely on.

### D3. The Settings toggle is truthful for built-ins

A built-in row shows on only when the kind is not turned off and is in the default list. Turning a built-in on clears the off flag and, if the `kinds` setting omits it, adds it through the existing settings backend, which writes the configuration file and applies it live. Turning it off only sets the flag, so turning it on again restores it on every board whose list includes it. The configuration write happens before the database change, so a failure leaves the kind off.

A kind added with Add kind is always in the default list, so its toggle is only the off flag. A setup-path Settings kind behaves like a built-in. Host kinds have no toggle.

### D4. Guidance is the kind's purpose

The "When and how to use it" text is `Kind.Purpose` (multi-line, up to 4096 bytes). For a Settings kind, saving guidance publishes the next immutable version with the new purpose through the same versioning code as `PublishKind`; items keep their stored version. For a built-in, the guidance is stored in the catalog row and applied when the latest built-in is loaded for discovery and posting. Built-in versions stay reserved for workflow changes shipped in code, so a guidance edit does not mint a built-in version. "Reset to default" clears the stored guidance.

The built-in default guidance now uses the wording from the board-usage skill, so the generated instructions carry the same advice agents already follow.

### D5. Custom kinds created in Settings clone the FYI preset

The setup path already clones the FYI preset for custom keys. Settings uses the latest FYI preset: subject and body, `open` and `resolved` states, agents can withdraw their own item silently, and the human can dismiss it or comment and dismiss. The key must be namespaced (`namespace/name`, lowercase letters, digits, `-` and `_`); the page suggests `local/<slug-of-label>`.

### D6. Deletion

Only Settings kinds can be deleted. The handler checks the kind can be deleted, removes the key from the `kinds` setting, and then marks the catalog row deleted and removes the key from every board's own list (a board left with an empty list falls back to the default list). The setting is written first so a failed database change never leaves a deleted key in it. Kind versions stay in the `kinds` table, so existing items render and can be answered and closed. Posting, re-kinding to it and adding it to a board list are rejected. Creating a kind with the same key later revives it as the next version.

### D7. At least one kind stays on

Turning off or deleting a kind is rejected when no published kind in the effective default list would remain.

### D8. MCP instructions

The MCP server sets `instructions` in its initialize (and discover) result through receiving middleware that renders the current effective default list with each kind's label, key and guidance, after the core board-usage rules. The stdio proxy fetches the daemon's instructions when the client initializes, using only an existing credential: registering the project stays on the first tool call, so starting a session has no side effects. Without a credential, or if the daemon is not running, it returns the core rules and tells the agent to call `board_kinds`. The text says it was fixed when the session started and to call `board_kinds` if unsure, because the list may have changed. Instructions above 24 KB list the remaining kinds by key only.

The SDK can send list-changed notifications for prompts and resources, but the HTTP transport is stateless and the proxy disables the standalone stream, so the server cannot push them. The change does not add a prompt or resource; `board_kinds` remains the live source and the limitation is documented.

### D9. REST for the Settings page

Owner-only routes under `/api/v1/settings/kinds`, mounted with the Settings page in standalone and embedded modes and protected by the same session, origin and CSRF checks:

- `GET /api/v1/settings/kinds` lists every catalog kind except deleted ones.
- `POST /api/v1/settings/kinds` with `label`, `key`, `guidance` creates a Settings kind (201).
- `PATCH /api/v1/settings/kinds/{key...}` with `guidance`, `reset_guidance` or `enabled` changes one kind.
- `DELETE /api/v1/settings/kinds/{key...}` deletes a Settings kind (204).

Validation errors use the existing invalid-input path (400 with the message). Changing a host kind or deleting a built-in returns 403.

## Risks / trade-offs

- A Settings page and a host might both edit the `kinds` setting; the last write wins, as today.
- Built-in guidance edits are not versioned. Old items of a built-in show the code's guidance for their version.
