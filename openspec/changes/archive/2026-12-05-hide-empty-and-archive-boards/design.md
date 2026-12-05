## Context

Decide builds its rail from `GET /api/v1/boards` and each board's item counts. A board is shown when it has open, deferred or task items, or when it is selected; other boards are omitted with no way back. Boards have a `hidden` flag that hosts use to remove boards from human review entirely. There is no owner-facing way to remove a board.

Decide saves response drafts in `localStorage` under the reviewer's principal ID, keyed by board ID and item ID. A fresh install reuses the same board and item IDs (the demo board, Getting started and the first project posts are created in the same order), so drafts the owner queued but never sent in an earlier install attach to the new items. Those drafts settle the new items in the rail counts (showing 0) and light the "queued response" dot.

## Goals / Non-Goals

**Goals:** hide empty boards without losing them, let the owner archive and restore boards, let agents bring archived boards back, protect host-managed boards, archive the finished onboarding board, and make the rail dot honest.

**Non-Goals:** deleting boards or items, archiving by agents or integrations, changing the host `hidden` flag, or a board-event read API.

## Decisions

- **D1 Archive is a board column, not `hidden`.** `boards.archived_at` (nullable timestamp) marks an archived board. `hidden` keeps its host meaning (denied to human credentials). Archived boards keep every access path; only Decide's rail and the `archived` field on listings change. Listings include archived boards by default, marked, so an agent can find a board to unarchive.
- **D2 Board events live in a new `board_events` table.** Item events require an item ID and feed delivery, so board lifecycle changes get their own table (`board_id, operation, at, principal_id, reason`). The service records `archived` and `unarchived` rows. No read API is added in this change.
- **D3 Who may archive.** A human principal with the respond grant (including a Decide browser session) or an administrator may archive. Agents and integrations get forbidden. A board with an external key is forbidden unless the service was told to allow host boards, which the embed option `AllowArchiveHostBoards` sets. The option is a service flag rather than a `Settings` field so Settings saves can't reset it. The human session response carries `archive_host_boards` so Decide can hide the control.
- **D4 Who may unarchive.** Anyone with read access to the board and a role of human, administrator or agent may unarchive it, explicitly or by posting. Integrations manage host boards through `hidden` and may also unarchive. Unarchiving an active board is a no-op that records nothing.
- **D5 Auto-unarchive on post.** `postOnBoard` clears `archived_at` and records an `unarchived` board event with reason `post` in the same transaction as the post, so the board returns with its new item.
- **D6 Getting started auto-archive.** After a human response closes an item on the onboarding board, the service archives it when the onboarding step is `complete` and no open items remain (pending domain todos keep it). The event reason is `onboarding_complete`.
- **D7 Rail model.** Decide keeps `selectableRows` for boards with open, deferred or task items plus the selected board. Other non-archived boards are counted as empty and shown in place only when expanded. Archived boards are excluded from rows, are not read for items, and are listed in an "Archived boards" disclosure with Restore. The expand state is stored in `localStorage` under one installation-wide key; storage failures fall back to collapsed.
- **D8 Remove board placement.** A "Board actions" (⋯) button next to the board heading opens a menu with Remove board, followed by an inline confirmation in the heading area. This is reachable at desktop and phone widths and works with the keyboard.
- **D9 Dot fix.** Drafts restored from storage are dropped when the stored item's `created_at` differs from the server item with the same key. The rail dot counts only records on open, available items.

## Risks / Trade-offs

- Old drafts without `created_at` (legacy format) keep the previous behavior.
- An archived board still receives agent answers and notices; this is intended so work isn't lost.
