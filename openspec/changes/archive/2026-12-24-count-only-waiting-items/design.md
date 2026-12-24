## Context

Each kind definition already has a `quiet` flag, meaning its items do not ask for the person's attention. The built-in todo kind sets it. The host's task kind is configured separately and has its own tab.

## Decisions

- An item is waiting when it is open, not deferred, not sent back, its kind is not quiet and it is not the host's task kind. A custom kind counts unless it is quiet.
- An item whose definition is unavailable counts, so work is not silently dropped.
- An action waiting on a trigger still counts, as before.
- Decide derives the number from the loaded items and their pinned definitions, not from the per-tab totals, which can mix quiet and normal custom kinds under Other and include deferred items while they are shown.
- The band reads per-kind counts and fetches the board's kinds only when a custom kind has open items.
- API `counts.open` keeps meaning every open item. Hosts and agents read it as an inventory.
- Alternative rejected: a `waiting` field in API counts. The server does not know which kind a host shows as Tasks, and both readers already have what they need.

## Risks

- The band looks up a custom kind in the board's current kinds, so an item of a quiet kind since removed from the board is counted there but not in Decide.
- The band uses each kind's current definition and Decide the version an item is pinned to, so the two can differ after a custom kind's `quiet` flag is republished while its items are open.
- The plugin does not know a host's task kind. A host that configures one and also runs the plugin needs that kind to be quiet, as Argus's is, or the band counts it.
- A plugin newer than its server keeps working: per-kind counts and the kinds endpoint already exist.
