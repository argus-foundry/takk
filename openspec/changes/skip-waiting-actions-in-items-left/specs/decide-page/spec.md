## MODIFIED Requirements

### Requirement: Items left

The selected board's "items left" number, in both its text and its accessible label, SHALL count only items waiting on the reviewer: open items that are not deferred, not sent back, not of a quiet kind and not of the host's task kind. Todo is a quiet kind. A custom kind SHALL count unless its definition is quiet, and an item with no available definition SHALL count. An action waiting on a trigger (`trigger_pending`) SHALL NOT count, and SHALL count again once it is no longer pending. It SHALL stay listed and counted in the Actions tab and rail. When the number is zero while actions of the board are waiting, the page SHALL say beside it how many are waiting, as a control that opens the Actions tab at the first one, and an empty tab SHALL say they are waiting rather than that nothing is left. A queued response that closes or sends back an item SHALL remove it from the number, and showing deferred items SHALL NOT add them. The tab counts and rail columns SHALL keep counting every kind. The label SHALL read "item left" for exactly one and "items left" otherwise.

#### Scenario: A board with todos and tasks

- **WHEN** a board has 7 open decisions, 6 FYIs, 15 actions, 3 todos and 49 tasks
- **THEN** it says 28 items left
- **AND** the tabs show 7, 6, 15, 3 and 49

#### Scenario: Only todos and tasks remain

- **WHEN** a board's only open items are todos and tasks
- **THEN** it says 0 items left, the board stays in the rail and both tabs still list their items
- **AND** an empty tab says the board has nothing waiting on the reviewer

#### Scenario: Custom kinds

- **WHEN** a board has one open item of a normal custom kind and one of a quiet custom kind
- **THEN** it says 1 item left and the Other tab shows 2

#### Scenario: Deferred items are shown

- **WHEN** the reviewer shows deferred items
- **THEN** the number does not change

#### Scenario: An item arrives while the page is open

- **WHEN** an agent posts a todo and then a decision to the selected board
- **THEN** the number rises only for the decision

#### Scenario: A waiting action

- **WHEN** a board has one open decision and one action whose trigger is pending
- **THEN** it says 1 item left and the Actions tab still lists the action as waiting

#### Scenario: The trigger is met

- **WHEN** an agent clears the pending trigger while the page is open
- **THEN** the number rises by one

#### Scenario: Only waiting actions remain

- **WHEN** a board's only open items are two actions with pending triggers
- **THEN** it says 0 items left and 2 waiting
- **AND** choosing "2 waiting" opens the Actions tab
