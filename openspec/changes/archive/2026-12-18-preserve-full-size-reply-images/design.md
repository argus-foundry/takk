## Context

The existing one-image staging route writes validated bytes in SQLite. REST and MCP currently share the original image read.

## Goals

- Preserve original screenshot detail for human use.
- Keep MCP image data within 3.5 MiB and a 2048-pixel long edge.

## Decisions

- Keep the existing upload dimension limits and one PUT per image.
- Generate the MCP representation on first authorized fetch. SQLite stores the derived MIME type and bytes on the original attachment row, so foreign-key deletion and redaction remove both together. The attachment transaction serializes cache population with cleanup.
- Preserve any original that fits both MCP limits. For larger images, resize with Go's image scaler, try PNG when the result has transparency, and use JPEG as needed. Derived copies use the decoded first frame.

## Risks and tradeoffs

The first MCP fetch may take longer while encoding. Later fetches reuse cached bytes. Embedded hosts need to allow a 25 MiB request body for full-size uploads.

## Migration plan

Add nullable cache columns. Existing attachments become eligible for lazy processing on their next MCP fetch.
