## Decisions

- **State:** `Status` gains an optional `isConnecting`, so a value saved by an older load still reads as not connecting. The mod publishes a connecting status when it starts, before the first poll.
- **When offline:** the poller counts failures before its first answer. The first failure publishes connecting again, and the next (about five seconds later, after the poll backoff) publishes offline. After any success a single failure is offline at once, with the last counts, as before.
- **Link while connecting:** kept, because the CLI can start the service itself.
- **Fallback reasons:** the pane opener returns a reason from a fixed set of strings (no link or tool output), the toast prefixes it, and `$.ui.log` records it. The CLI's "turned off in Settings" refusal is silent because off is the default.
