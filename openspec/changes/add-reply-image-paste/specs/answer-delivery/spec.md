## ADDED Requirements

### Requirement: Reference reply images in bounded notices

For accepted feedback with images the notice SHALL indicate the image count and include the live attachment IDs in the structured receipt reference. Notices and events SHALL omit image bytes. Full attachment descriptors SHALL be recoverable through the authorized receipt independently of event retention and acknowledgment. Redaction SHALL remove covered attachment references and image counts while preserving the notice ID, receipt reference, acknowledgment state and unaffected feedback.

#### Scenario: An offline agent returns after the event window

- **WHEN** an agent polls with a retained pending notice for an image reply whose events have expired
- **THEN** the notice points to the receipt and its images, which remain available to the recipient

#### Scenario: Redact one image reply in a mixed notice

- **WHEN** a pending notice includes image replies on two items and only one is covered by redaction
- **THEN** a later poll has the same notice ID and receipt references, with image counts and IDs only for the unaffected reply
