## Why

Decide's rail fills up with boards that have nothing waiting, and those boards can't be reached or put away. Today an empty board simply vanishes from the rail unless it is selected, so the owner can't open it again. There is also no way to remove a board the owner no longer wants, such as the demo board or a finished Getting started board. Separately, a rail dot that means "queued response or needs another look" shows on boards whose counts are all zero, because browser drafts saved for one installation attach to new items that reuse the same IDs after a fresh install.

## What Changes

- Decide hides boards with no open or deferred items behind a "Show N empty boards" control at the bottom of the rail and in the phone drawer. The control expands them in place and remembers its state per browser. The selected board and the ancestors of visible boards stay visible.
- The owner can remove a board from Decide. Removing archives it: the board leaves the rail, keeps its items and history, and appears under an "Archived boards" disclosure with Restore. Archiving is a human (owner) action; agents and integrations can't archive.
- Posting a new item to an archived board unarchives it and records a board event. A new MCP tool `board_unarchive`, REST route and client method let an agent restore a board without posting. Unarchiving also records a board event.
- Archived boards stay readable and answerable with existing credentials. Board listings mark them `archived: true` and include them by default.
- Boards with an external key (host-managed) can't be archived unless the embedding host sets the additive option `AllowArchiveHostBoards`.
- The Getting started board is archived automatically when the human finishes the flow by closing its last open card after setup is complete.
- The rail dot only shows for responses queued on open items or items that need another look. Browser drafts saved for an item are discarded when the server's item with the same ID was created at a different time.

## Capabilities

### Modified Capabilities

- `decide-page`: rail visibility of empty boards, archive and restore controls, and the attention dot.
- `board-items`: board archive and unarchive semantics, automatic unarchive on post and board events.
- `board-api`: archive and unarchive routes and the `archived` board field.
- `board-mcp`: the `board_unarchive` tool and archived boards in board discovery.
- `embedded-board-service`: the `AllowArchiveHostBoards` option and client methods.
- `first-run-onboarding`: archive the Getting started board when the flow finishes.

## Impact

`internal/store` (migration), `internal/board` (boards, items, onboarding, human sessions), `internal/api` (routes, Decide page), `internal/mcp`, `client`, `embed`, `internal/server`, e2e browser tests, README, docs/settings.md and RELEASE.md. Hosts see a new `archived` field and `archived_at` timestamp on boards and an opt-in embed option; no host change is required.
