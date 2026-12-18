## 1. Response storage and delivery

- [ ] 1.1 After approval, add scenario tests for staging limits and expiry, atomic binding, idempotent replay, authorization, redaction cutoff and permanent deletion.
- [ ] 1.2 Add the SQLite migration and shared service operations for staged and committed images. Integrate redaction cleanup with the board-change redaction implementation.
- [ ] 1.3 Extend bounded notices and receipt reads. Test restart, event retention, acknowledgment and a mixed notice after redaction.

## 2. REST and MCP

- [ ] 2.1 Test upload and read authorization, Origin and CSRF enforcement, response headers and size boundaries. Implement the scoped HTTP routes and optional JSON attachment IDs.
- [ ] 2.2 Test native image results through Streamable HTTP and the stdio proxy. Implement `board_receipt_attachment` and update the board pull guidance.

## 3. Decide and framed verification

- [ ] 3.1 Test paste, drop, removal, note requirements, revision conflicts, retry after reload and unsupported proxy responses. Implement drafts, previews and frozen attachment submission.
- [ ] 3.2 Verify the strict image CSP and standalone Decide. Track **Argus Decide proxy attachment support** separately and verify the same-origin framed flow through the deployed proxy once available.
- [ ] 3.3 Run `openspec validate --all --strict` and `make build test vet`.
