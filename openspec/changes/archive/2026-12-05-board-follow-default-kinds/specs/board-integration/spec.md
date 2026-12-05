## ADDED Requirements

### Requirement: Hosts return boards to the default kinds list

The Go client SHALL expose `ResetBoardKinds`, which sends `follows_default` true, and SHALL report `FollowsDefault` on board settings reads. `SetBoardSettings` SHALL always send an explicit list and SHALL NOT reset. Release notes SHALL tell hosts that pinned lists at board creation how to reset those boards.

#### Scenario: A host resets boards it pinned

- **WHEN** a host calls `ResetBoardKinds` for a board it gave an explicit list
- **THEN** the returned settings have `FollowsDefault` true
- **AND** the board offers kinds the owner adds in Settings afterwards
