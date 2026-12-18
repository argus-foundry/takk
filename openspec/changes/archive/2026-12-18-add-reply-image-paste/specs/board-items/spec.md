## ADDED Requirements

### Requirement: Store reply images with response history

The service SHALL validate response attachments against the submitting principal, board, item and expected revision. Only responses that deliver feedback SHALL accept attachments. An attachment SHALL count as comment content and SHALL NOT satisfy a required answer note. The service SHALL store image bytes in its SQLite database and bind them to the receipt atomically with the accepted response, event and notice. Unbound uploads SHALL expire after 24 hours and SHALL be reclaimed.

#### Scenario: A revision conflict prevents binding

- **WHEN** an action attempts to attach an image staged for an older item revision
- **THEN** the action creates no receipt or attachment binding and emits no notice

#### Scenario: Each action keeps its own outcome

- **WHEN** a batch contains a valid image reply and another action that attempts to use a different item’s upload
- **THEN** the valid reply commits with its image and the mismatched action is rejected

### Requirement: Clean up images with their feedback

Committed images SHALL remain available while their receipt and item remain, including after acknowledgment and reversible archive or hide. Redacting an authored comparison SHALL remove image bytes and descriptors for responses to revisions covered by its redaction cutoff and discard staged uploads for those revisions in the same transaction. A retry SHALL NOT restore a redacted attachment. Permanent deletion of the receipt, item or board SHALL remove its attachment bytes and references.

#### Scenario: Redaction covers an older image reply

- **WHEN** a comparison redaction covers the revision answered with an image
- **THEN** the stored image is removed and receipt reads and retries expose no descriptor for it
- **AND** images attached to feedback on later revisions remain available

#### Scenario: Remove a board permanently

- **WHEN** an authorized operation permanently deletes a board
- **THEN** its staged images, attached images and references are removed
