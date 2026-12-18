## Why

Decide currently discards screenshot detail to meet a browser upload limit. Reviewers need the original image, and agents need a copy that fits model image inputs.

## What changes

- Stage original images up to 25 MiB and keep the existing browser fallback for images that exceed upload or canvas limits.
- Serve the original from the protected receipt route and bound the image delivered over MCP.
- Cache derived bytes in SQLite with the original and remove both together.

## Capabilities

### Modified capabilities

- `decide-page` preserves eligible pasted and dropped files.
- `board-api` enforces the upload limit and serves original bytes.
- `answer-delivery` describes original attachment metadata.
- `board-mcp` bounds image payloads on both transports.
- `board-items` covers cache cleanup with attachment deletion.

## Impact

Decide, the attachment REST route, SQLite migration and MCP receipt tool change. Framed hosts need to allow the larger PUT body.
