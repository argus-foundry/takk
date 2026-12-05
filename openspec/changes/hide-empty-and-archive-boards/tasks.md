## 1. Service

- [ ] 1.1 Add `boards.archived_at` and the `board_events` table migration
- [ ] 1.2 Add `Archived`/`ArchivedAt` to boards and include archived boards in listings
- [ ] 1.3 Add `ArchiveBoard` (human or administrator; host boards guarded) and `UnarchiveBoard`
- [ ] 1.4 Unarchive on post with a board event
- [ ] 1.5 Archive Getting started when the flow finishes
- [ ] 1.6 Add the host-board flag and `archive_host_boards` on human sessions

## 2. Surfaces

- [ ] 2.1 REST archive and unarchive routes and client methods
- [ ] 2.2 MCP `board_unarchive`
- [ ] 2.3 Embed option `AllowArchiveHostBoards`

## 3. Decide

- [ ] 3.1 Show N empty boards control with remembered state
- [ ] 3.2 Remove board menu and inline confirmation
- [ ] 3.3 Archived boards disclosure with Restore
- [ ] 3.4 Drop drafts for reused item IDs and limit the rail dot to open items

## 4. Tests and docs

- [ ] 4.1 Service, REST, client, MCP and embed tests
- [ ] 4.2 Chromium tests at desktop and phone widths
- [ ] 4.3 README, docs/settings.md and RELEASE.md
