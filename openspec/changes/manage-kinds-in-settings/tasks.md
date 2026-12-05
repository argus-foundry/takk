## 1. Kind catalog

- [ ] 1.1 Add the `kind_settings` migration and classify existing custom kinds
- [ ] 1.2 Record origins from `PublishKind`, the setup path and Settings
- [ ] 1.3 Filter discovery and posting by the catalog; return configured lists from board settings reads
- [ ] 1.4 Add service methods to list, create, edit guidance, reset, turn on or off and delete kinds, with the last-kind guard
- [ ] 1.5 Rewrite the built-in default guidance

## 2. REST and Settings page

- [ ] 2.1 Mount owner-only `/api/settings/kinds` routes with the Settings page
- [ ] 2.2 Replace the comma-separated field with the Kinds section

## 3. MCP

- [ ] 3.1 Generate instructions at initialize over HTTP and stdio
- [ ] 3.2 Update the board-usage skill

## 4. Tests and docs

- [ ] 4.1 Service tests for each catalog rule
- [ ] 4.2 REST tests for the kinds endpoints
- [ ] 4.3 MCP tests for instructions in a new session and the proxy fallback
- [ ] 4.4 Browser test of the Kinds section
- [ ] 4.5 Document Kinds in `docs/settings.md` and the README
