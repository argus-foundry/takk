## Why

Agents ask questions or report things in chat after the person has walked away, so nobody sees them. The board exists for that, but an agent that assumes the person is watching does not use it.

## What Changes

- The Claude Code mod adds a short "consider the board" hint as context to a turn the person did not start, when the previous reply asked a question that got no answer, or after several such turns in a row with the person away. It never blocks or requires anything.
- Two settings, `hint.turns` (3) and `hint.away_minutes` (5), tune the away trigger.
- Every hint is logged to the board's `server.log`.
- The detection logic is one self-contained module over the transcript and the current time, so another host can mirror it.

## Capabilities

### New Capabilities

- `board-hint`: when the Claude Code mod reminds an agent of the board.

### Modified Capabilities

None.

## Impact

`plugin/hooks` (new `hint.ts`, `register.tsx`, `connect.ts`), `internal/config` (two settings, shown in Settings), docs and changelog. No API, storage or MCP change. Sessions with the plugin disabled are unaffected.
