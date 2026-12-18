## ADDED Requirements

### Requirement: Deliver redaction invalidations without authored text

A redaction that changes stored history SHALL emit a content-free item invalidation in the same transaction, including when its authored revision stays the same. Events SHALL continue to carry metadata only. Persisted notice summaries SHALL omit subjects copied from redacted revisions of the affected item. Redaction SHALL preserve notice IDs, references, delivery and acknowledgment state, and unaffected entries in notices for mixed batches.

#### Scenario: A pending notice quotes an old subject

- **WHEN** a pending notice contains a subject from a revision covered by redaction
- **THEN** a subsequent poll returns the same notice ID and receipt reference without the redacted subject
- **AND** unrelated entries in the same notice continue to be delivered

#### Scenario: Redaction is the only change

- **WHEN** a caller polls after redaction alone
- **THEN** the cursor can advance past an item invalidation containing no previous content
