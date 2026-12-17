## Context

The latest authored comparison sits inside the SQLite item payload. The event stream records IDs, revisions and operations without item content. Regular and imported response receipts can hold full item snapshots and annotations with quotes or surrounding text. Pending inbox summaries can quote the subject, and a reopened decision can carry the old selected option label. Decide also keeps fetched comparisons and can persist annotation excerpts in draft recovery.

## Goals and scope

- Remove the comparison and earlier service-managed copies of authored text for the item in one operation.
- Keep current content, response outcomes, independently written feedback and the item lifecycle accessible.
- Cover live board data and supported Decide sessions. Backups, exports, clipboard contents and physical SQLite page erasure are outside the redaction guarantee.

## Decisions

### Replace the comparison with metadata

Store the latest comparison's revision and redacted state without its before or after snapshots or change note. Keep the redacted-through revision on the live item so a later edit can create a normal comparison while Decide still knows which cached drafts need sanitizing. A marker explains the missing text while preserving attention and acknowledgment behavior. Merely hiding the diff leaves the old text recoverable.

### Support atomic edits and redaction by itself

Use `redact_previous: true` on REST item PATCH and MCP `board_update`. With a material edit, redact the comparison created by that edit and apply the ordinary edit and reopening rules. By itself, the flag targets the latest comparison and works on open and terminal items without an authored revision increment. Check the existing expected item revision on both paths. An authenticated, response-capable human uses the same REST PATCH for redaction alone within the current board and item review scope. Author permission is based on the authenticated author principal, including any existing actor binding used to distinguish authors under a shared integration credential.

### Remove stored copies in the same transaction

Treat the revision immediately before the redacted edit as the latest covered revision. Clear authored snapshots and source excerpts from receipts tied to covered revisions. For imported receipts whose source revision cannot be established, clear the copied authored data for that item conservatively. Keep receipt identity, result, revision metadata, response choice IDs, notes and annotation comments. Exact retries replay the sanitized receipt. Preserve stale answer identity and feedback while clearing any label copied from covered content. Rebuild any affected persisted notice summary using the retained references and safe content. Keep unaffected entries in mixed notices. Use revision and provenance to select records and fields. Matching removed strings would miss normalized text, truncated subjects and annotation excerpts.

### Invalidate loaded comparisons

Send an item invalidation even if the authored revision is unchanged. Decide uses the redacted state to discard cached, rendered and in-flight comparison results. Draft review uses the redaction cutoff to strip copied excerpts and preserve typed feedback and reconfirmation state.

## Risks and tradeoffs

- Clearing complete historical snapshots can remove benign context from older receipts. Keeping the action metadata and written feedback preserves the audit and replay function.
- Persisted notice summaries are formatted strings. Rebuild affected summaries from receipt references so a truncated old subject cannot survive partial string replacement.
- A comparison may arrive after another session redacts it. Refresh comparison state on invalidation and ignore superseded requests after redaction is observed.

## Migration plan

Existing rows need no bulk rewrite. Read redaction metadata as optional and sanitize applicable existing rows on demand. Persist a content-free comparison record in a shape that older readers cannot use to reconstruct the removed text. A rollback cannot restore the removed snapshots or excerpts.

## Open questions

### Should older receipts lose their full authored snapshots?

- Clear the authored snapshots and source excerpts through the redacted revision. This covers typed fields, truncated copies and imported history at the cost of some benign context.
- Clear only fields identified as removed in the latest comparison. This keeps more context, but older copies can differ in format, wording or truncation.

**Recommendation** — Clear the full authored snapshots and source excerpts through the redacted revision, as specified in this draft. Preserve response metadata and written feedback.
