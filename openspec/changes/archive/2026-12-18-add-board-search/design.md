## Decisions

- **Shared service method.** `Service.Search` runs one read-only query over `items` joined to `boards` with the same board-access predicate used for every other read, so hidden boards, board membership and session board selections apply unchanged. Archived boards and resolved items are included.
- **Matching.** A query that is digits, optionally prefixed with `#`, matches the item with that number first. Every query also matches a case-insensitive substring of the subject, body or the reviewer's note. Case folding uses SQLite `lower`, so it folds ASCII letters only.
- **Ordering.** Exact number match, then open items (deferred counts as open), then resolved items; newest item number first within each group. The default limit is 20 and the maximum 50.
- **No MCP tool.** The request is for the Decide UI. A search tool can reuse `Service.Search` later.
- **Navigation.** Choosing a result reuses the existing launch path (`board` and `item` parameters), which already selects the board, opens history for resolved items and handles archived boards.
