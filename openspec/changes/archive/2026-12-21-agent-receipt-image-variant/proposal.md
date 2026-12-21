## Why

Argus delivers Decide reply images to agents through embedded REST. The receipt attachment route currently serves the full-size image, while the smaller agent copy is available through standalone MCP.

## What changes

- Add `variant=agent` to the receipt attachment GET.
- Expose the variant through the public Go client.

## Capabilities

### New capabilities

### Modified capabilities

- `board-api` gains agent image retrieval through REST and the Go client.

## Impact

The receipt attachment handler and Go client gain binary image retrieval for agents.
