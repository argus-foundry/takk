## Decisions

### A state flag, not a state name

A kind state can carry `awaits_agent`. Only the action preset sets it; custom kind publication rejects it. Entering such a state records `sent_back` on the item, and counts, attention and reopening key on that record. A custom kind that happens to name a state `returned` is unaffected.

### The reason lives on the item

`sent_back` holds the receipt identity, who sent it, the note, annotations, attachment IDs and time, so the page and `board_list` show the reason without reading receipts. Leaving the state removes it; the receipt keeps the history. Comparison redaction clears annotation source text there as it does in receipts.

### Upgrade open actions once

Items pin their kind version, so open actions would never get the button. Version 2 only adds to version 1, so a schema migration repins non-terminal action items. It changes no revision, read state or content. Finished actions keep version 1.

The migration advances `user_version`, so an older binary refuses the database outright. Without it, an older binary would open the database and then fail on every board holding a version 2 action, which any newly posted action creates anyway.

Alternative rejected: editing the version 1 definition in place breaks the rule that a published version never changes, and hosts may cache definitions by version.

### Dismiss for the agent

Replacing a sent-back action must not require recording it as done. `dismiss` is allowed only from `returned`, to agents who authored or are assigned the item, integrations and administrators, and is silent. People do not get it; they have Done.

### Result `sent_back`

The receipt and notice use a new result, so no host can read it as a resolution or a comment by accident.
