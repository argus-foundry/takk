## Context

`boards.kinds` is null for a board that follows the default list and a JSON array for a board with its own list. The service already treats null as "default"; nothing writes null after a list is set.

## Decisions

- **A dedicated `follows_default` field, not `"kinds": null`.** A nil Go slice marshals to `null`, so a host that passes an unset list would silently reset the board. An explicit boolean cannot be sent by accident. A write that sends neither field, `null`, both, or `follows_default: false` alone is rejected with 400.
- **Reads keep `kinds` as the configured list** (own list, or the default list, without deleted kinds, with turned-off kinds). `follows_default` is additive, so clients that ignore it behave as in v0.10.x. Writing back a value read from a following board pins that list, as it did before; the Go client's `SetBoardSettings` always sends a list and `ResetBoardKinds` is the only way to reset.
- **The response to a write reports the kinds the board now offers** (effective kinds), as before, plus `follows_default`.
- **Only the manage-board grant can reset**, and only on unscoped credentials, matching `SetBoardKinds`.
- **No Settings or Decide control.** There is no per-board kinds control in the browser, so this is API only.
