## MODIFIED Requirements

### Requirement: Clean up images with their feedback

Committed images SHALL remain available while their receipt and item remain, including after acknowledgment and reversible archive or hide. Redacting an authored comparison SHALL remove image bytes and descriptors for responses to revisions covered by its redaction cutoff and discard staged uploads for those revisions in the same transaction. A retry SHALL NOT restore a redacted attachment. Permanent deletion of the receipt, item or board SHALL remove its attachment bytes and references. Redaction and permanent deletion SHALL remove any cached MCP copy in the same transaction as the original.

#### Scenario: Redaction covers an older image reply

- **WHEN** a comparison redaction covers the revision answered with an image
- **THEN** the stored image and any cached MCP copy are removed and receipt reads and retries expose no descriptor for it
- **AND** images attached to feedback on later revisions remain available

#### Scenario: Remove a board permanently

- **WHEN** an authorized operation permanently deletes a board
- **THEN** its staged images, attached images, cached MCP copies and references are removed
