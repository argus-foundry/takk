## Context

Decide queues a note, choice and annotations against an item revision, then freezes stable action IDs and sends JSON batches by board. The service already commits receipts and notices together. Agents poll `board_answers` for bounded notices and use `board_receipt` for full feedback. This proposal starts from `cc00d5f` on `origin/main`. The board-change redaction work is on `argus/takk-changes/board-change-redact` at `6dce9c2` and defines the cutoff this change will use.

## Goals / non-goals

- Let someone paste a clipboard screenshot into the existing reply composer and let the item’s feedback recipient view it directly in an image-capable MCP client.
- Reuse the response queue, receipt grants and redaction lifecycle. Argus proxy changes and general-purpose file attachments are outside this change.

## Decisions

### Paste or drop into the note field

Support PNG, JPEG, WebP and GIF, up to two images per reply, each at most 2 MiB. Accept clipboard image files with Cmd+V or Ctrl+V and file drops on the note field. Keep ordinary text pasting and use the existing feedback queuing behavior. An image-only comment keeps the item open. An image can accompany a selected answer, but any required text still has to be supplied. For an FYI, adding an image to a pending silent dismissal switches to Comment and dismiss when permitted. Every other silent transition stays ineligible for attachments.

Show each thumbnail with a keyboard-accessible Remove button. Use local object URLs for previews, revoke them when previews are removed or replaced, and keep draft blobs in IndexedDB under the same review scope, board, item and creation identity as existing drafts. Freeze attachment IDs and blob contents alongside the action payload before sending. Keep local copies through uncertain results and revision conflicts. Require reconfirmation after conflict. Offer download of the local image when an unsent draft becomes unsendable. Clear submitted or discarded blobs from the draft store. Surface local persistence or upload failures alongside the affected draft.

### Upload bytes separately, then commit the response

On Submit, stage each image with `PUT /api/v1/boards/{board}/items/{item}/reply-attachments/{attachment}`. The browser generates an opaque random ID. Send one raw image body per request with the expected item revision in `X-Expected-Revision`. Validate the respond grant, board, item, revision, actual image format and canvas size before storing the blob. Limit the canvas to 8192 pixels per side and 32 megapixels. The raw body cap is 2 MiB, and the existing JSON body cap stays 2 MiB. Bound pending staging to 32 images per board and submitting principal. Expire unbound rows after 24 hours, reclaim them during service maintenance and check expiry on use.

The existing JSON response action gains optional `attachment_ids`. Bind only the caller’s live staged rows for that board, item and revision to that action’s receipt. Reject duplicate IDs, more than two, mismatches and already-bound IDs on a new action. Commit the binding, response, receipt, event and notice together. Each failed action retains the existing per-action outcome. If an upload fails before the board batch is sent, hold only the affected action and show its failure.

An identical staging retry is idempotent. Compare bytes and binding metadata and reject changed content under the same ID. On an uncertain response, replay the frozen JSON action first so an already-accepted action can recover its receipt without uploading again. If the action was unaccepted and its staged images expired, restage the identical local bytes under the frozen IDs and replay the same action. Keep the response fingerprint check ahead of attachment lookup so redacted receipts can replay safely. Use new action and attachment IDs after a definitive revision conflict and explicit reconfirmation.

### Store images with the receipt and inherit its access

Store validated bytes as BLOBs in the service’s SQLite database. Keep board, item and original response revision in the attachment row, and bind accepted rows to the receipt’s board, submitting principal and action ID. Put only descriptors in receipt responses. Keep committed images while their receipt and item remain, including after acknowledgment, event pruning, ordinary edits or reopen, and reversible archive or hide operations.

Use the redaction cutoff on the **original revision the person responded to**. In the same transaction that establishes the cutoff, delete affected committed and staged bytes, remove their descriptors from receipt views, including idempotent replays, and remove counts and IDs from pending notice views while preserving receipt pointers and notice state. Block staging or binding against revisions covered by that cutoff. Permanent receipt, item or board deletion removes the corresponding bytes and references. Redaction applies to the live store and service reads. Independently retained backups and copies already delivered to clients follow their own retention.

### Deliver an actual image through MCP

Add an image count to the bounded text summary per affected receipt. Put up to two opaque attachment IDs on each structured receipt reference. The existing maximum of 16 batch entries still bounds the notice. `board_receipt` returns the live list of descriptors (ID, media type and byte size) so the agent can recover them even after acknowledgment. A new `board_receipt_attachment` tool uses the board, submitting principal, action and attachment IDs to return one MCP image content block, with base64 bytes and the verified MIME type. The stdio proxy and Streamable HTTP must preserve the image block. Teach clients to get the images before acknowledging a handled notice. Other clients can read the text and descriptors through the existing tools.

Expose the same lookup at `GET /api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}`. Share the receipt authorization check and blob lookup inside one service operation. Require current board access and the same receipt grant as `GetReceipt` (submitting principal with respond permission, eligible inbox recipient, or authorized administrator). Browser requests also require a valid review session and same-origin rules, and uploads require existing Origin and CSRF checks. Attachment IDs confer no access. Serve the validated MIME type with `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. Keep Decide’s CSP and add only `img-src 'self' blob:` for protected same-origin image routes and document-created previews. Preserve the existing same-origin frame policy.

### Argus Decide proxy attachment support

The current Argus Decide proxy in `internal/api/decisions_takk.go` forwards the JSON response route but its method/path allowlist excludes the proposed PUT and GET. The inspected proxy streams allowed requests without a separate body size cap. The **Argus Decide proxy attachment support** follow-up should allowlist only those two routes and methods, keep forwarding the review cookie, Origin and CSRF header, and verify the raw 2 MiB boundary through the deployed proxy and any ingress limit. It should also verify no-store on image reads and keep the existing same-origin frame behavior. If framed Decide encounters an older proxy or a 413 from ingress, keep the draft and explain how to reopen standalone Decide. Provide copy and image download controls so the reviewer can recreate the reply if standalone uses a different origin.

## Risks / trade-offs

- Two 2 MiB images cover typical screenshots and bound any single upload or MCP fetch. Larger captures need a smaller crop or export. A largest-image MCP result carries about 2.67 MiB of base64 before framing, so verify both transports and the owning agent’s client before release.
- SQLite gives the response and its image binding a shared transaction. Retaining images with receipts increases database and backup size. The staging quota bounds abandoned uploads and raw image bodies keep the existing notification and response-batch budgets independent of image size.
