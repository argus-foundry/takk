## Decisions

- Normalization runs in the MCP layer before the shared validator, so REST keeps the strict shape and MCP agents get leniency. Validation errors are produced by the board package and name the exact property.
- The credential is still registered on the first board tool call, as specified. The band recognizes the "no board credential" failure and shows a neutral state. Eager registration would reverse the "initializing SHALL NOT register" rule and is left to the owner.
- A hidden pane is a normal state, not a failure: the external browser opens only when the page did not load, the tab is gone or the link is refused.
- The phone breakpoint for the header and footer moves from 600 to 480px. The drawer layout at 850px is unchanged.
