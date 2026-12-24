## ADDED Requirements

### Requirement: Blocking items call for attention

A blocker SHALL be an item counted in "items left" whose `blocking` field is true; a queued response that closes or sends back the item SHALL remove it. Decide SHALL update every blocker marker as items arrive, change and resolve, and SHALL show nothing at all, not a zero, where there are no blockers. Markers SHALL carry an icon and text or a number, not colour alone, SHALL be legible in every built-in theme, and SHALL NOT animate in a loop, play sound or raise a browser notification. "Items left" SHALL include blockers and not add them again.

Each board with blockers SHALL be marked in the desktop board list and the phone drawer with their number, distinct from the action count, with the accessible name "N blocking". The board list order SHALL NOT change. The selected board's header SHALL show "N blocking" next to "items left" as a button that opens the tab holding the first blocker, searching tabs in their order, and focuses that card. Each tab that holds a blocker SHALL be marked and SHALL say so in its accessible name. Where the board list is collapsed behind the board picker, the picker SHALL show the number of blockers on boards other than the selected one.

Blockers SHALL be shown ahead of other items in their tab, including ones that arrive or become blocking while the page is open, without moving the card being read on screen.

#### Scenario: A blocked board that is not selected

- **WHEN** one board has two blocking actions and another, with ordinary actions, is selected
- **THEN** only the first board's row is marked "2 blocking"
- **AND** on a phone the board picker says 2 blocking on other boards and the drawer marks that board

#### Scenario: Go to the first blocker

- **WHEN** the reviewer is on the Decisions tab of a board with blocking actions and presses "2 blocking"
- **THEN** the Actions tab opens with the first blocking action focused
- **AND** the blocking actions are listed ahead of the other actions

#### Scenario: A blocker arrives and is resolved

- **WHEN** an agent posts a blocking action while Decide is open, and later resolves it
- **THEN** the markers appear and then disappear without a reload
- **AND** the new card is listed ahead of the ordinary actions

#### Scenario: A queued response

- **WHEN** the reviewer queues Done or Send back for a blocking action
- **THEN** it leaves the blocker count at once

#### Scenario: Deferred and sent-back items

- **WHEN** a blocking action is deferred or sent back
- **THEN** it is not a blocker, even while deferred items are shown

#### Scenario: No blockers

- **WHEN** no board has a blocker
- **THEN** no marker, button or blocking text is present

#### Scenario: Custom kinds

- **WHEN** items of a normal and a quiet custom kind both have `blocking` true
- **THEN** only the normal one is a blocker
