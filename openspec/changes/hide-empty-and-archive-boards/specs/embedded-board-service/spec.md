## ADDED Requirements

### Requirement: Host board archiving option

The embed options SHALL include `AllowArchiveHostBoards`, false by default. When false, boards with an external key SHALL NOT be archivable and Decide SHALL NOT offer Remove board for them. When true, they SHALL be archivable like other boards. The typed REST client SHALL provide `ArchiveBoard` and `UnarchiveBoard`.

#### Scenario: Host keeps lifecycle control by default

- **WHEN** a host embeds the service without the option and a human tries to archive a board it created with an external key
- **THEN** the archive is refused as forbidden

#### Scenario: Host opts in

- **WHEN** a host sets `AllowArchiveHostBoards`
- **THEN** a human can archive and restore the host's boards
