## ADDED Requirements

### Requirement: Send back control on todos

An open todo that is not started SHALL offer Send back beside Done, Dropped and Start it, and SHALL behave as Send back does on an action: a number key, tooltip and keyboard help, a note box labelled as the reason, a required reason, text annotations and a sent-back card with the reason. The sent-back card SHALL offer Done, Dropped, Start it and a comment note, and no Defer. It SHALL NOT be offered as the next item to answer or counted in board or tab totals, and its board SHALL NOT be hidden as empty. The controls SHALL work at desktop and phone widths.

#### Scenario: Send back without a reason

- **WHEN** a person presses Send back on a todo with an empty note
- **THEN** the note box has focus, an inline error shows and nothing can be submitted

#### Scenario: A sent-back todo card

- **WHEN** a person submits Send back with a reason
- **THEN** the card stays with its reason, the Todos count drops and it can still be started, done or dropped

#### Scenario: A started todo

- **WHEN** a todo is started
- **THEN** it offers no Send back
