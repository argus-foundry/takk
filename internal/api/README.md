# REST v1

JSON endpoints use the `/api/v1` prefix and `Authorization: Bearer <credential>`.
The service derives identity and grants from the credential on every request.
Send request objects with `Content-Type: application/json`. Protected responses
use `Cache-Control: no-store`. Errors are objects with `code` and `message`.

## Boards and kinds

| Method and path | Input and result |
| --- | --- |
| `GET /boards` | `after_id`, `limit`. Returns `{boards, next_id?}`. Archived boards are included with `archived: true`. |
| `POST /boards/resolve` | `{}` resolves the caller's default or selected board. `{board_id}` resolves an explicit board. Returns the board. |
| `POST /boards` | `{name, select_for_session?, external_key?}`. With a key, an administrator or integration creates or retrieves the board in the current namespace. Returns status 201. |
| `GET /boards/{board}` | Returns identity and ownership plus `external_key`, `parent_board_id`, `title`, `sort_order`, `hidden`, `archived`, and `archived_at` when archived. |
| `POST /boards/{board}/archive` | Humans with the respond grant (including a Decide session with its CSRF token) and administrators archive the board. Agents and integrations get 403, and so does a board with an external key unless the host set `AllowArchiveHostBoards`. Items, history and access are kept. Returns the board. |
| `POST /boards/{board}/unarchive` | Any principal that can read the board returns it to the rail. Posting an item to an archived board also unarchives it. Returns the board. |
| `PATCH /boards/{board}` | Administrators and integrations with board management access can update metadata. An empty external key clears it and a zero parent ID clears the parent. |
| `POST /boards/counts` | `{board_ids?}`. Returns `{boards}` with a `board_id` and counts per board. Omit the list to count all accessible boards. |
| `GET /search` | `q` and optional `limit` (default 20, at most 50). Finds items on every readable board, archived boards included. Digits with an optional `#` match that item number first; any text also matches a case-insensitive substring of the subject, body or reviewer note (ASCII letters only). Open items come before resolved ones. Returns `{results}`, each with `id`, `board_id`, `board_title`, `board_archived`, `kind`, `subject`, `state`, `resolved`, `deferred` and `exact_id`. Blank or over-long (200 bytes) queries are invalid. |
| `PUT /boards/selection` | `{board_id}` changes the caller's session selection. Zero clears it. Returns 204. |
| `GET /boards/{board}/settings` | Returns `{kinds, follows_default}`: the board's configured kind keys, including turned-off kinds, and whether the board has no list of its own and follows the installation default. |
| `PATCH /boards/{board}/settings` | Exactly one of `{kinds: [...]}`, which gives the board its own list, or `{follows_default: true}`, which removes it so the board follows the installation default list. Returns `{kinds, follows_default}` with the kinds the board now offers. A body with neither, a null `kinds`, or both is a 400. |
| `PUT /boards/{board}/members/{principal}` | `{allowed: true}` grants membership. False revokes it. Returns 204. |
| `GET /boards/{board}/kinds` | Returns `{kinds}` with the current enabled definitions, including purpose, fields, states, transitions, and display hints. |
| `POST /kinds` | Publishes a namespaced kind definition as a new immutable version. Returns the published definition with status 201. |

## Items and responses

| Method and path | Input and result |
| --- | --- |
| `GET /boards/{board}/items` | Optional `kind`, `state`, `include_closed`, `include_deferred`, `include_definitions`, `include_comments`, `after_id`, and `limit`. Returns `{items, counts, cursor, next_id?, definitions?, comments?}`. With `include_comments=true`, `comments` holds the caller's own comments on the listed items that are still open, oldest first and at most the latest 10 per item: `{item_id, action_id, principal_id, note?, annotations?, attachment_ids?, at}`. |
| `GET /boards/{board}/items?order=recent_terminal` | Optional `kind`, `exclude_kind`, `state`, `include_definitions`, `page_cursor`, and `limit`. Returns `{items, cursor, next_page_cursor?, definitions?}`. |
| `POST /boards/{board}/items` | `{kind, subject, body, fields?, assignee?, actor?}`. Returns the created item with status 201. |
| `GET /items/{item}` | Returns the complete item, including its current `revision` and pinned `kind_version`. |
| `GET /items/{item}/kind` | Returns the pinned kind definition. |
| `PATCH /items/{item}` | `{expected_revision, subject?, body?, fields?, actor?, change_note?, reopen_answered?, redact_previous?, kind?, force_refresh?, integration_only_update?, expected_generation?}`. A null field value removes the field. Returns the updated item. |
| `GET /items/{item}/change` | Returns the latest authored comparison `{item_id, before, after, note?, reopened?, at, pending}` under the same visibility rules as `GET /items/{item}`. Each side carries its `revision`, `kind`, `kind_version`, `subject`, `body` and authored `fields`. A redacted response contains `redacted: true` and the comparison `revision` and omits `before`, `after` and `note`. Returns 404 when the item has no recorded edit. |
| `PATCH /items/{item}/attention` | `{expected_revision, read}` marks read/unread, or `{expected_revision, deferred}` defers/restores. Accepts optional `as_human`. Returns the current item. |
| `POST /items/{item}/migration` | `{expected_revision, kind_version, fields?}` migrates an item to the selected version of its kind. Returns the updated item. |
| `POST /items/import` | Administrators submit `{items}` with up to 100 historical items in one transaction. Returns `{items}` in input order. |
| `POST /boards/{board}/responses` | `{actions: [...], as_human?}` submits 1–16 actions. Returns `{results}` in input order. |
| `GET /boards/{board}/receipts/{action}` | Recovers a receipt submitted by the caller, or one addressed to the caller when `author` is the submitting principal. |

List pages default to 50 items with a maximum of 100. Pass the returned
`next_id` as `after_id` to advance. When a board page is exactly full, the
next page can be empty. Item counts cover the whole board, including
`open`, `deferred`, `closed`, `unread`, `ready`, and `returned`, with `by_kind` breakdowns.
Ready items are open, non-deferred and have no pending trigger.

A human sends an action, or a todo not yet started, back with the `send_back`
action and a note, annotation or reply image. The receipt result is `sent_back`. The item stays
unresolved in `returned` and carries `sent_back` (`action_id`, `principal_id`,
`revision`, `by`, `note`, `annotations`, `attachment_ids`, `at`). It was not
done. It counts only as `returned`, cannot be deferred, and reopens on the next
authored edit that changes it. Search results mark it `sent_back`. With
`include_definitions=true`, match each item's `kind` and `kind_version` to
a definition's `key` and `version` in that page.

With `order=recent_terminal`, the list includes only finished items, ordered
by their terminal transition's `updated_at` descending and then by ID
descending. Use `kind` for a single kind or `exclude_kind` to omit one. Keep
the board and filters the same and pass the opaque `next_page_cursor` as
`page_cursor` to advance while present. Reusing a cursor with another board
or a different `kind`, `exclude_kind`, or `state` returns HTTP 400. A `state`
filter applies after the index seek and can scan the whole finished history
when matches are sparse. This order uses the same limits
and board authorization as the default list. It ignores `include_closed`
and `include_deferred`, omits board counts, and rejects a nonzero `after_id`.
The response's `cursor` is still the board's event cursor.

Kind fields marked `integration_only` require an administrator or integration
for writes. A `json` field supports up to 64 KiB of structured data.

Administrators and integrations with edit access can change the `kind` of an
open, unstarted item in its initial state to a kind enabled on the item's
board. The supplied fields replace the existing fields and the item pins
the enabled definition's latest version.
`force_refresh: true` advances the revision and clears read even if the
item's content is identical.

A material edit to an item's kind, subject, body or authored fields records
the latest authored comparison: the version before the edit and the version
it produced. Integration-only fields, action and todo `trigger_pending`, a
force refresh with identical content, attention changes and responses record
nothing and leave the existing comparison as it was. `change_note` is optional
plain text of at most 480 bytes after trimming that says what changed and why.
A blank note means none, and a note with no content change changes nothing. An
invalid note returns HTTP 400 naming `change_note`. Items and board snapshots
carry `change_revision`, the revision the latest recorded edit produced, and
`change_unread` while that edit is unread, and `change_after_read` when the
edit came after the human had seen the item. The human has seen it when it was
read, when an earlier edit is still unread, or when the edit reopens an answered
decision. An edit before that records the comparison but sets neither flag.
Marking the item read at its current revision acknowledges the edit and keeps
the comparison.

The item author can send `redact_previous: true` with the edit that removes
sensitive content or send it alone with `expected_revision` after the edit.
A human with response access can redact an existing comparison without editing
current content. Redaction alone works on closed items and keeps the current
item revision. The item and snapshots expose `change_redacted` for the latest
comparison and `redacted_through_revision` for older covered revisions.

Redaction clears older authored snapshots and source excerpts from receipts and
removes copied subjects from inbox summaries. Affected receipts identify cleared
item content with `item_redacted` and cleared annotation excerpts with
`annotation_sources_redacted`. Response IDs, outcomes, written feedback and exact retry
behavior are preserved. Retry returns the sanitized receipt. Redaction emits the
content-free `change_redacted` item event.

A built-in decision answered by a human is closed, and editing it returns
HTTP 409. To revise it, send a material edit with `reopen_answered: true` and
the update grant the edit needs. The same item returns to its initial state,
unread, with `prior_answer` holding the earlier answer's `action_id`, the
`revision` it answered (omitted when no receipt records it), `choice`, `choice_label`, `note`, `resolved_by`, `at`
and `stale: true`. A redacted earlier answer omits its copied option label.
Retrying the original action ID replays its receipt, with any covered copies
redacted. A new answer needs a new
action ID and the current revision, and closing the item clears
`prior_answer`. Reopening a deferred decision also restores it. Reopening
without a material edit, on an open item, or with `kind`, `force_refresh` or
`integration_only_update` returns HTTP 400, or HTTP 403 when the caller may
not use those integration flags at all.
Setup-board decisions and items closed any other way stay closed (HTTP 409).
Reopening a decision on an archived board unarchives the board, as a post does.

`integration_only_update: true` accepts only protected fields. Supply
`expected_generation` from the item's `storage_generation` (zero when
omitted) and the current authored `expected_revision`. A successful change
advances the storage generation and emits an updated event. The authored
revision, timestamp and read state stay intact. Administrators and
integrations can also supply `expected_generation` on ordinary edits.
Every change to a protected field advances the generation.

Imported items supply their original positive `id`, `board_id`, pinned
`kind_version`, `resolved_by_role` when known, and other historical item fields. Use the state from the
pinned kind, such as `resolved` for a finished preset decision, and
store the original result in `outcome`. Include any historical annotations
and receipts. An exact retry returns the current item. A conflicting ID returns
HTTP 409 with the ID in the message. Imports create no events or notices.

Each batch action carries `action_id`, `item_id`, `expected_revision`, and
`action`, plus optional `choice`, `note`, `annotations`, and integration
`actor`. The action must match a transition in the item's pinned kind.
Administrators and integrations can include a protected `fields` patch on a
terminal transition and guard it with `expected_generation`. Kind authors can use `silent_roles` to suppress feedback
notices for specific roles. Decision and FYI version 2 dismissal accepts
notes up to 64 KiB. Decision dismissal notifies the recipient when a human
dismisses it. Agents can dismiss a decision or close a started todo on the
latest presets when they authored the item or are assigned to it.

On responses and attention requests, administrators and integrations with
delegation and response grants can supply `as_human` with a registered human
principal ID. Both the caller and the human need access to the board. The
human's grants and transition permissions apply, and the receipt or attention
event records the caller in `relayed_by`. Relayed responses use the same receipt
namespace as direct human responses.

Reusing an accepted action ID with the exact payload returns the stored
receipt, including `original_revision` and `original_updated_at`. A different
payload with that ID conflicts. On uncertain delivery,
retry the original payload. On a definitive revision conflict, review the
current item before submitting a new action ID with its current revision.

An item edit with a stale revision returns HTTP 409. A response batch can
return HTTP 200 with mixed outcomes. Each accepted result includes a
`receipt`. Rejected results report `conflict`, `closed`, `forbidden`,
`not_found`, or `invalid`. Inspect each result by `action_id` and `item_id`.

## Replay and inbox

| Method and path | Input and result |
| --- | --- |
| `GET /events` | `board_id`, optional `cursor`, `limit`, and `wait_ms` (0–30,000). Administrators and integrations can omit `board_id` for a cross-board stream. Returns `{events, cursor, more, resnapshot}`. |
| `GET /events/head` | Same `board_id` and authorization scope as `GET /events`. Returns only `{cursor}` for the current head. |
| `GET /inbox` | `board_id` and optional `limit`. Administrators and integrations can omit `board_id` to read their notices across accessible boards. Feedback includes the actor's display name. |
| `POST /inbox/ack` | `{board_id?, notice_ids}`. Administrators and integrations can omit the board to acknowledge across accessible boards. Returns `{acknowledged}`. |
| `POST /inbox/wake-claim` | `{board_id, notice_ids, claim, release?}`. Returns `{changed}` with the number claimed or released by this attempt. |

Start with a board item snapshot and pass its cursor to `/events`.
Process event IDs idempotently and continue from each returned cursor.
If `resnapshot` is true, fetch a fresh item snapshot. Use the inbox to recover
durable answers and comments, and acknowledge each notice after handling it.
To follow from the current head, capture it before fetching fresh snapshots,
then pass it as `cursor` to `GET /events` in the same scope. Changes that
commit after the head are available in the stream, subject to event retention.
Leave the cursor blank to replay cross-board history. Keep cross-board cursors
separate from single-board cursors. After rebuilding state for a cross-board
gap, resume with the cursor returned alongside `resnapshot`.
The mod claims pending notices before a wake, and a claimed notice carries
`wake_claimed: true` until released or acknowledged. The claim is a unique
attempt identifier. Release it only if the hint definitely did not enter the
session.

## Sessions

| Method and path | Input and result |
| --- | --- |
| `POST /agent-sessions` | Unrestricted administrators supply `{principal_id, board_id, ttl_seconds}` for a registered agent. TTL is 1–86,400 seconds. Returns `{token, token_id, expires_at}` with status 201. |
| `POST /human-tickets` | A human supplies `{board_ids, return_link?}` for up to 256 accessible boards by default. An unrestricted administrator also supplies a registered human's `principal_id`. The optional link takes `{url, label}`. Returns `{ticket}` with status 201. |
| `POST /human-sessions` | The page sends `{ticket}` with the same-origin `Origin` header. Exchange returns a board-scoped, HTTP-only cookie and `{principal_id, csrf, can_respond, expires_at}` with status 201. |
| `GET /human-sessions/current` | Returns the browser session metadata for the current cookie. |

The launch URL is `/decide#ticket=<ticket>`. An optional `board` or `item`
query parameter selects the initial view. The ticket expires after 90 seconds,
can be exchanged once, and is removed from the fragment before exchange.
The review session expires within eight hours and inherits the issuing
credential's earlier expiry or revocation. Cookie-authenticated mutations
require the same-origin `Origin` and `X-CSRF-Token` headers. Every board
operation still checks the reviewer's current membership and grants.

Set `trusted_origins` in the standalone TOML file or
`embed.Options.TrustedOrigins` to the public HTTP(S) origins of a reverse
proxy serving `/decide`, its assets and the human-session API paths. List
origins as browsers send them, with a lowercase host and default ports
omitted. Prefer preserving the public Host. When the proxy replaces it,
enable `trust_forwarded_headers` or `embed.Options.TrustForwardedHeaders`
and have the proxy replace `X-Forwarded-Host` and `X-Forwarded-Proto` with
its request metadata. The cookie uses the API path and is marked Secure
when the public origin uses HTTPS.
