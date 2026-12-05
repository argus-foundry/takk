# Project context

Takk gives agents a durable human attention board. Agents post items through REST or MCP. Humans review and answer on `/decide`. Agents recover answers from a durable inbox. The Claude Code board mod wakes eligible idle sessions. Other standalone clients, including Codex, pull via MCP with skills and supported hooks.

## Stack and deployment

- One long-lived Go binary with SQLite and an Iris-style background process. Local single-user and independently hosted single-user operation are part of v1.
- REST, MCP and the browser share application operations and authorization rules. Embedding hosts integrate over REST or the embed package.
- The installer controls ownership, enabled kinds and delivery. Decision, FYI, action and todo are built-in definitions. Callers with the appropriate grants can publish custom kinds and create named boards.
- Use the module path `github.com/argus-foundry/takk` and distribute the Claude Code plugin from that repository.

## Conventions

- Use OpenSpec changes and test against their scenarios before implementing behavior. Run `openspec validate --all --strict` and `make build test vet` before committing.
- Use board, item, kind, post, update, resolve, list, decide and answer in public contracts and package names. Keep agent-facing tools, skills and instructions brand-free. Derive installation identifiers from the central Go brand constant.
- Store item changes, receipts and corresponding notices in one transaction. Require revision checks for edits and stable action IDs for retryable responses. Recheck authorization on reads, writes and polls.
