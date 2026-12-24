## Cause

The preset card's button handler treated a press on the chosen button as "toggle off" and, with a note present, replaced it with a comment. Custom kind cards were already idempotent.

## Response buttons

A press sets that response. One mapping stays: Dismiss on an FYI that has a note, annotation or image means Comment and dismiss, which is what the button already meant. No button needs toggle behaviour: every response can be removed with Clear queued response, which moves beside the "Will send" line.

## Outcome wording

One function derives the words from the draft and the item's transitions, so the open card, folded line and Queued responses page cannot disagree. It reports text that will not travel: a note typed after Dismiss on an FYI is not sent, and the line says so.

## Sent comments

Comment responses do not change the item; their text lives only in receipts. `GET /api/v1/boards/{board}/items?include_comments=true` adds `comments`: the caller's own receipts with result `commented` for the listed items that are still open, newest last, at most 10 per item. It reads `receipts` and `imported_receipts` through the existing board-and-actor key, so there is no schema change.

Redaction already rewrites receipts and deletes covered images, so reading them again cannot bring redacted content back. The person's own note stays, as redaction already specifies. The page does not save sent comments with drafts in browser storage.

Alternative: keep sent comments only for the browser session. Rejected because the data is already on the server.
