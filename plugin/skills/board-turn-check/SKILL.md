---
name: board-turn-check
description: Use at the end of every turn, and whenever the human says they answered something, to pull pending board answers when no automatic wake-up is running. Also use after the session was told new answers are waiting.
---

# Board answer check

Answers reach you only when you ask for them, unless this session was woken by a message saying new answers are waiting. Check at the end of every turn in which you posted a board item earlier in this session, or any time the human mentions the board.

1. Call `board_answers` with the board id (use `board_list_boards` if you do not have it) and no `wait_seconds`. It returns at once.
2. If `notices` is empty, say nothing about the board and stop. Do not report that nothing arrived.
3. For each notice, read the full feedback with `board_receipt`, using the board ID, principal ID and action ID from the notice. Fetch relevant images with `board_receipt_attachment` before acknowledging.
4. Act on the answer before anything else. If acting needs the human again, post a new item.
5. Call `board_acknowledge` with the ids of the notices you handled, after you act on them.
6. Keep the event cursor `board_answers` returned and pass it on the next check.

Never acknowledge a notice you did not read and handle. If the call fails, tell the human once and continue; the answers stay in the inbox until you can read them.
