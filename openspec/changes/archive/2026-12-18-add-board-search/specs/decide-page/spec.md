## ADDED Requirements

### Requirement: Search items from the header

Decide SHALL show a 🔍 button with an accessible name in its header on every board view, including when the header folds into the menu. Activating it SHALL open a compact search box. Typing an item number or text SHALL search every board the session can read after a short pause. Each result SHALL show the item number, subject, board title and whether the item is open or resolved. Choosing a result SHALL show that item on its board, including resolved items and archived boards. Enter SHALL choose the first result, the arrow keys SHALL move between results and Esc SHALL close the box. The box SHALL fit narrow screens.

#### Scenario: Jump to an item on another board

- **WHEN** a reviewer opens search on one board, types an item number and presses Enter
- **THEN** Decide shows that item on its own board

#### Scenario: Close with Escape

- **WHEN** the search box is open and the reviewer presses Esc
- **THEN** the box closes and the page's other shortcuts work again
