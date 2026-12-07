## ADDED Requirements

### Requirement: Same-origin framing

The Decide page SHALL allow pages of its own origin to frame it, with `frame-ancestors 'self'` in its content security policy, and SHALL refuse every other framer. It SHALL NOT send an `X-Frame-Options` header that contradicts this. Every other page and asset, including Settings, SHALL keep `frame-ancestors 'none'`.

Inside a frame the page cannot close a tab and cannot show a page that refuses framing, so it SHALL NOT offer Submit & close in its controls or shortcut list, and the Submit & close shortcut SHALL submit like Submit, leaving the board in place. The host return link SHALL open in the top window, the Settings link SHALL open in a new tab, and the page SHALL NOT offer to move the review to another address. Outside a frame these controls SHALL behave as before.

#### Scenario: A same-origin page frames Decide

- **WHEN** a page on the board's origin loads a review link in a frame
- **THEN** the board loads and answers can be submitted from the frame

#### Scenario: Another origin tries to frame Decide

- **WHEN** a page on a different origin frames Decide, or any page frames Settings
- **THEN** the browser refuses to display it

#### Scenario: Submit and close shortcut inside a frame

- **WHEN** the framed page has queued responses and the human presses Command+Shift+Enter or Control+Shift+Enter
- **THEN** the responses are submitted and the board stays usable, with no closing confirmation

#### Scenario: Links inside a frame

- **WHEN** the framed page shows a host return link and a Settings link
- **THEN** the return link navigates the top window and Settings opens in a new tab

## MODIFIED Requirements

### Requirement: Submit shortcut

Command+Enter and Control+Enter SHALL submit the queued responses from anywhere on the Decide page, including while a card, a folded receipt, selectable text, an annotation or a text field has focus, and adding Shift SHALL use Submit & close, or Submit when the page is inside a frame. The focused control SHALL NOT also act on that key press, and plain Enter SHALL keep the behaviour of the focused control. The annotation comment editor SHALL keep the shortcut for saving its comment, and an open dialog SHALL keep it from submitting.

#### Scenario: Submit right after picking an option

- **WHEN** the human picks an option, focus is on a folded receipt and they press Command+Enter or Control+Enter
- **THEN** the queued answer is submitted and the receipt does not reopen

#### Scenario: Plain Enter on a receipt

- **WHEN** a folded receipt has focus and the human presses Enter without a modifier
- **THEN** the receipt reopens and nothing is submitted
