## Context

The failing calls came from a real Claude desktop session. The decision call never reached the server: the client could not parse JSON with an unescaped `"real product"`, so only guidance can prevent it. The action call reached the server, which set `trigger_pending` because a trigger was present, and then refused `trigger_pending` together with `blocking`.

## Decisions

- **Trigger on a blocking action is descriptive.** The server sets `trigger_pending` only when the action is not blocking. The alternative, rejecting the post with a clear message, would still fail the first-time agent for an intent that is not wrong. An explicit `trigger_pending: true` on a blocking action is still rejected, with a message naming the fix.
- **Named errors everywhere in the post path.** Subject, body, kind key, required fields, field types, unknown fields, size and the trigger rules each say which field and what is expected.
- **Silent success in the pane opener.** The confirmation is the pane showing Decide. All diagnostics use `$.ui.log(..., { to: 'debug' })`.
