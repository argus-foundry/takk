## Why

Agents say things like "Need an answer on 3939", and the reviewer cannot tell which board item 3939 is on. Decide only shows one board at a time, so finding an item means opening boards one by one.

## What changes

- Add `GET /api/v1/search?q=` that searches items across every board the caller can read, by item number or by text.
- Add a 🔍 search button to the Decide header, visible on every board view, that opens a compact search box with results that navigate to the item.

## Capabilities

### Modified capabilities

- `board-api` gains the search resource.
- `decide-page` gains the header search.

## Impact

Browser clients and agents get a new read-only route. Hosts that reverse-proxy an allowlist of API routes must also proxy `GET /api/v1/search`. No data or schema changes.
