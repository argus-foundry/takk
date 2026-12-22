## Why

Decide's local file URLs point at the reviewer's device. A remote reviewer needs a preview served by the host that owns the files.

## What changes

- Make local paths copyable in standalone Decide and previewable when a host configures a file endpoint.
- Provide a reusable, mobile-friendly modal for host-served files.

## Capabilities

### Modified capabilities

- `decide-page` gains local file previews with copy-only fallback.
- `embedded-board-service` exposes the host viewer configuration and endpoint contract.

## Impact

Decide page configuration, its local-path assets and the Go embedding API.
