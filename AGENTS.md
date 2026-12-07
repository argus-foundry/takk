# Repository instructions

- Follow OpenSpec. Put behavior changes in deltas, get approval before implementing a new feature, and test against the scenarios before implementing. This bootstrap stops at the CLI skeleton pending Aaron’s approval.
- Run `openspec validate --all --strict` and `make build test vet` before committing.
- Every release updates `CHANGELOG.md` in the same pull request: move the Unreleased entries under the new version, then run `make site-changelog` so the site's changelog page matches.
- Use Go and SQLite for the standalone service. Keep board operations shared across REST, MCP and browser entry points.

## Rename-cheap naming

- Use board, item, kind, post, update, resolve, list, decide and answer. Keep tool names, descriptions, prompts and skill instructions brand-free.
- Use MCP tools such as `board_post`, `board_list`, `board_update` and `board_resolve`, REST resources under `/api/boards/…` and `/api/items/…`, and skills such as `board-post`.
- Keep the product name in the Go brand constant in `internal/brand` and the module path. Derive the binary name, data directory, MCP server registration name, environment variable prefix, plugin ID and service label from the constant. Generate distribution metadata that needs the name.
- Keep package directories generic, including `internal/board`, `internal/store`, `internal/api` and `internal/mcp`. The command entrypoint lives under `cmd/`.
