## ADDED Requirements

### Requirement: Send back control on actions

An open action SHALL offer Send back beside Done, with a number key, tooltip and keyboard help like other responses. Choosing it SHALL label the note box as the reason. Choosing it without a note, annotation or image SHALL focus the note box and show the inline error, and SHALL NOT allow submission. Actions that can be sent back SHALL accept text annotations. Typing a note without choosing a response SHALL still queue a comment.

A sent-back action SHALL show that it was sent back and not done, with the reason, without a blocking marker. It SHALL offer Done and a comment note. It SHALL NOT be offered as the next item to answer. It SHALL NOT count in board or tab totals, and its board SHALL NOT be hidden as empty. The controls SHALL work at desktop and phone widths.

#### Scenario: Send back without a reason

- **WHEN** a person presses Send back with an empty note
- **THEN** the note box has focus, an inline error shows and nothing can be submitted

#### Scenario: A sent-back card

- **WHEN** a person submits Send back with a reason
- **THEN** the card stays with its reason, the Actions count drops and no Blocking marker shows
