## ADDED Requirements

### Requirement: Submit shortcut

Command+Enter and Control+Enter SHALL submit the queued responses from anywhere on the Decide page, including while a card, a folded receipt, selectable text, an annotation or a text field has focus, and adding Shift SHALL use Submit & close. The focused control SHALL NOT also act on that key press, and plain Enter SHALL keep the behaviour of the focused control. The annotation comment editor SHALL keep the shortcut for saving its comment, and an open dialog SHALL keep it from submitting.

#### Scenario: Submit right after picking an option

- **WHEN** the human picks an option, focus is on a folded receipt and they press Command+Enter or Control+Enter
- **THEN** the queued answer is submitted and the receipt does not reopen

#### Scenario: Plain Enter on a receipt

- **WHEN** a folded receipt has focus and the human presses Enter without a modifier
- **THEN** the receipt reopens and nothing is submitted
