## 1. Shared service and stored history

- [x] 1.1 Write service scenarios for author and human authorization, stale targets, atomic edit and redaction, closed items, no-op retries and subsequent normal edits.
- [x] 1.2 Add the shared redaction operation and content-free comparison state, preserving item attention and lifecycle.
- [x] 1.3 Test and implement cleanup of native and imported receipts, prior-answer labels, annotation excerpts and persisted notice summaries. Verify replay, mixed notices and rollback on failure.

## 2. REST and MCP

- [x] 2.1 Test and expose `redact_previous` via REST and MCP, including scoped human use, required revisions, response shapes and unchanged behavior when omitted.
- [x] 2.2 Update API documentation and tool guidance with the redaction contract.

## 3. Decide

- [x] 3.1 Test and implement the human redaction action and redacted state in open and closed cards.
- [x] 3.2 Test and implement invalidation, in-flight comparison discard and draft excerpt cleanup across reloads.

## 4. Verification

- [x] 4.1 Run strict OpenSpec validation and `make build test vet`.
