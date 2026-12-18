## ADDED Requirements

### Requirement: Redact a previous version through board update

`board_update` SHALL accept optional boolean `redact_previous` under the same author authorization and revision checks as REST. The tool description SHALL explain that the flag removes the stored comparison and its covered historical copies and can accompany the edit that removes sensitive content or be sent by itself. Redaction alone SHALL be accepted without content fields. Existing calls that omit the flag SHALL keep their current behavior.

#### Scenario: An author redacts after making an edit

- **WHEN** the author calls `board_update` with the item ID, current expected revision and `redact_previous: true`
- **THEN** the service clears comparison content and returns the current item with redaction metadata
