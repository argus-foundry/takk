## ADDED Requirements

### Requirement: Sent comments on the item list
The item list SHALL accept `include_comments=true` and then return `comments`: the caller's own comment responses on the listed items that are still open, oldest first and at most the latest 10 per item, each with its item, action ID, principal, note, annotations, image attachment IDs and time. It SHALL read the stored receipts and SHALL reflect redaction. It SHALL NOT return another principal's comments.

#### Scenario: Two principals comment
- **WHEN** two principals comment on one open item and one of them lists with `include_comments=true`
- **THEN** only that principal's comment is returned

#### Scenario: The item closes
- **WHEN** a commented item is resolved
- **THEN** its comments are not returned
