## Why

A board's kinds are either the installation default list or an explicit list set through board settings. A board with an explicit list never picks up kinds the owner adds later in Settings > Kinds, and nothing can put it back on the default list. Embedding hosts that wrote an explicit list when they created boards are stuck: the owner's new kinds never appear on those boards.

## What changes

- Add a way to return a board to the default list: `PATCH /api/v1/boards/{board}/settings` with `{"follows_default": true}`.
- Board settings reads, and the response to a write, report `follows_default` next to `kinds`, so callers can tell a board with its own list from one that follows the default. `kinds` keeps meaning the configured list, including turned-off kinds, so existing read-modify-write callers still round-trip.
- A write must send exactly one of `kinds` (a list) or `follows_default: true`. A missing or `null` `kinds` with no reset was previously stored as an empty list; it is now rejected, because `null` is also how a nil Go slice marshals.
- Add `client.ResetBoardKinds` and a `FollowsDefault` field on `client.BoardSettings`. `SetBoardSettings` always sends an explicit list.

## Capabilities

### New capabilities

### Modified capabilities

- `board-items`: a board can return to the default list and then follows Settings kinds as they are added, turned off and deleted.
- `board-api`: the board settings read and write contract.
- `board-integration`: host-facing client method and the upgrade path for hosts that pinned lists.

## Impact

`internal/board` (service methods), `internal/api` (board settings handler), `client`, docs and release notes. No schema change: a board follows the default when its stored list is null. Existing boards keep their current lists. Embedding hosts opt in per board.
