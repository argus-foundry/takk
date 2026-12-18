## Why

A screenshot often shows what a reply is referring to faster than a written description. Decide currently accepts text and annotations, so the person replying has to find another way to get the screenshot to the agent that owns the item.

## What changes

- Let reviewers paste or drop up to two PNG, JPEG, WebP or GIF images, each up to 2 MiB, into a decision answer or item comment. Show a removable thumbnail in the draft.
- Save images with accepted feedback and let the receiving agent retrieve each one through MCP.
- Scope image access to the parent receipt and remove stored images when that feedback is redacted or permanently deleted.

## Capabilities

### New capabilities

### Modified capabilities

- `decide-page` — image drafts, recoverable submission and same-origin previews.
- `board-items` — attachment validation, persistence and lifecycle.
- `answer-delivery` — bounded notices that point to image attachments.
- `board-api` — authenticated upload, response binding and image reads.
- `board-mcp` — receipt descriptors and retrieval as native image content.

## Impact

- Decide, the versioned REST API, SQLite migrations, shared response handling, MCP and board pull guidance.
- The **Argus Decide proxy attachment support** follow-up enables the upload and read routes in framed Decide. Standalone Decide uses the same request contract.
