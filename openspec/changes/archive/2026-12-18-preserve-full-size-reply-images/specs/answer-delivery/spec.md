## MODIFIED Requirements

### Requirement: Reference reply images in bounded notices

For accepted feedback with images the notice and structured receipt reference SHALL indicate the image count. Notices and events SHALL omit image bytes. Full attachment descriptors SHALL be recoverable through the authorized receipt independently of event retention and acknowledgment. Descriptors SHALL report the original verified media type and stored byte size. Redaction SHALL remove covered image counts while preserving the notice ID, receipt reference, acknowledgment state and unaffected feedback.

#### Scenario: An offline agent returns after the event window

- **WHEN** an agent polls with a retained pending notice for an image reply whose events have expired
- **THEN** the notice points to the receipt and its images, which remain available to the recipient

#### Scenario: Read metadata for an image with a derived copy

- **WHEN** a caller reads the receipt after MCP has derived a smaller copy
- **THEN** the attachment descriptor retains the original media type and byte size

#### Scenario: Redact one image reply in a mixed notice

- **WHEN** a pending notice includes image replies on two items and only one is covered by redaction
- **THEN** a later poll has the same notice ID and receipt references, with an image count only for the unaffected reply
