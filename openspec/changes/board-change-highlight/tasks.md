## 1. Approve the behavior

- [ ] 1.1 Record Aaron's decision on submitted answers and update the design and deltas before implementation.

## 2. Add scenario coverage

- [ ] 2.1 Add shared service tests for latest comparison retention, validation, restart and upgrade, excluded updates, and edit versus acknowledgment races.
- [ ] 2.2 Add decision lifecycle tests for eligibility, removed choices, receipt retries, and answering the revised item at its current revision.
- [ ] 2.3 Add REST and MCP tests for request parity, omitted fields, old clients, and access to previous content.
- [ ] 2.4 Add browser tests for fresh loads, live and reloaded drafts, visible diffs, acknowledgment, prior versions, and submitted-answer status.

## 3. Implement shared storage and transports

- [ ] 3.1 Persist the previous and resulting authored content, note and acknowledgment state in the shared board update flow.
- [ ] 3.2 Implement the approved submitted-answer lifecycle using the current access, revision, receipt and delivery rules.
- [ ] 3.3 Expose the optional update inputs, authorized comparison reads and lightweight snapshot state. Update the REST contract and MCP tool guidance.

## 4. Update Decide

- [ ] 4.1 Render the badge, note, changed fields, body lines, and structured option changes across supported item cards.
- [ ] 4.2 Wire revision-checked acknowledgment and access to the previous version on open cards and in closed history.
- [ ] 4.3 Preserve draft feedback across refresh and reload, require reconfirmation after edits, and show historical answer context using the approved policy.

## 5. Verify

- [ ] 5.1 Run `openspec validate --all --strict` and `make build test vet`.
- [ ] 5.2 Exercise the browser flow for an unread edit, a queued decision edit, and an edited submitted decision.
