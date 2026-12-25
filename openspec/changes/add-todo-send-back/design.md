## Decisions

### Reuse the action mechanism

The `awaits_agent` state flag, the `sent_back` record, counts, attention, reopening, deferral refusal and reply images already key on the record, not on the kind. Todo version 4 only adds the state and transitions.

### A returned item accepts what an open item accepts

For actions that is Done and comment. For todos it is Done, Dropped, Start it and comment, plus the agent's silent dismiss. Nothing accepts a second send back.

### Start it and Defer

- Send back is offered only before a start. Start it tells the agent to go; Send back says not started, not done, over to you. A started todo keeps only comment.
- Starting a sent-back todo is the person changing their mind: it clears `sent_back` and stamps the start.
- Sending back clears a deferral, and a sent-back todo cannot be deferred, so the agent keeps seeing it.

### Upgrade open todos once

As for actions, a data migration repins built-in todos still in state `open` (deferred and commented ones included) to version 4, changing no revision, read state or content. Started todos cannot be sent back and closed ones are history, so both keep their version; moving a version 1 or 2 started todo would also change who may resolve it. One consequence: a version 1 or 2 todo that was open at the upgrade and is started afterwards follows the current rule, where its authoring agent may also resolve it. Versions 2 and 3 only added to version 1 (a command field, then that rule), so older open todos gain both. The migration advances `user_version` so an older binary refuses the database: without it, an older binary opens it and fails on any board holding a version 4 todo, which every newly posted todo is.

Alternative rejected: adding the transitions to the published versions in place. It needs no migration but breaks the rule that a published version never changes.
