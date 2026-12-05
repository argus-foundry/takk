## ADDED Requirements

### Requirement: Return a board to the default kinds list

A credential that may set a board's kinds SHALL be able to remove the board's own list so the board follows the default list again. A following board's configured kinds SHALL be the default list, so it SHALL offer kinds the owner adds later in Settings and SHALL stop offering kinds the owner deletes. Turned-off kinds SHALL stay hidden from discovery and posting on a following board. Resetting a board that already follows the default SHALL succeed and change nothing. Board settings reads SHALL report whether the board follows the default list.

#### Scenario: A reset board gains and loses Settings kinds

- **GIVEN** a board with its own list that omits a kind the owner added afterwards
- **WHEN** the board is returned to the default list
- **THEN** the board offers that kind
- **AND** a kind the owner adds later is offered too
- **AND** a kind the owner then deletes is no longer offered

#### Scenario: Turned-off kinds stay hidden after a reset

- **GIVEN** a board whose own list includes todo, and the owner turned todo off
- **WHEN** the board is returned to the default list
- **THEN** discovery does not list todo
- **AND** the configured list still names todo so turning it on restores it
