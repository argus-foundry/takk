## 1. Response storage and delivery

- [x] 1.1 Exercise staging, expiry, receipt replay, session scope and redaction in scenario tests.
- [x] 1.2 Add the SQLite migration, binding and cascade deletion for reply images, and integrate redaction cleanup.
- [x] 1.3 Extend bounded notices and receipt reads. Test notice identity across redaction.

## 2. REST and MCP

- [x] 2.1 Test upload and read authorization, Origin and CSRF enforcement, response headers and size boundaries. Implement the scoped HTTP routes and optional JSON attachment IDs.
- [x] 2.2 Cover native image results through Streamable HTTP and the stdio proxy. Implement `board_receipt_attachment` and update the board pull guidance.

## 3. Decide and framed verification

- [x] 3.1 Implement clipboard and drop handling, previews and frozen attachment submission. Cover a 6 MiB paste, multiple uploads and reload in Chromium.
- [x] 3.2 Cover the strict image CSP and standalone Decide. Record **Argus Decide proxy attachment support** as a separate host follow-up.
- [x] 3.3 Run OpenSpec validation, the build, tests, vet and the e2e suite before releasing.
