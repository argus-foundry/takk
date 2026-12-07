## ADDED Requirements

### Requirement: Submit shortcut

Cmd+Enter and Ctrl+Enter SHALL submit the queued responses from the Decide page whichever card or card content has focus, including a folded receipt, an annotatable passage and an annotation card, and with Shift SHALL submit and close. The focused element SHALL NOT also act on the key. Enter without Cmd or Ctrl SHALL keep its action on the focused element. The annotation comment box SHALL use Cmd+Enter and Ctrl+Enter to save its comment. Open dialogs and drawers, and the completion animation of an answer, SHALL NOT submit.

#### Scenario: Submit right after picking an option

- **WHEN** the human picks an option, focus rests on the folded receipt and they press Cmd+Enter or Ctrl+Enter
- **THEN** the queued answer is submitted and the receipt does not reopen

#### Scenario: Submit from a focused passage or annotation

- **WHEN** a response is queued and the human presses Cmd+Enter or Ctrl+Enter on a focused passage or annotation card
- **THEN** the queued response is submitted

#### Scenario: Plain Enter on a receipt

- **WHEN** the human presses Enter on a focused receipt
- **THEN** the card reopens and nothing is submitted
