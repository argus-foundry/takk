## Context

Claude Code starts plugin MCP servers with the session and does not retry one that failed. `/<plugin>:quickstart` can only run after that. Reproduced with an isolated home and config in `e2e/first_install_test.go`: the first request of the session offers no board tools.

## Goals / Non-Goals

**Goals:** the session that runs quickstart can use the board tools without any extra step.

**Non-Goals:** starting the service or creating board data from the MCP launch; changing how an installed CLI is upgraded.

## Decisions

- **Provision in the launcher's `mcp` command**, using the same verified download and Go fallback as quickstart. The proxy already lists its tools without a running service and connects on each call, so nothing else changes.
  - Rejected: waiting for quickstart to record the CLI path. Claude Code gives up on a server that has not answered `initialize` in about 30 seconds, and the person may run quickstart much later.
  - Rejected: a shell stub that answers MCP until the CLI appears. It would reimplement the protocol and depend on tool list change notifications.
  - Rejected: only telling the person to reconnect. It keeps the broken first run; it stays as the fallback text.
- **A slow or offline first download** can still leave the session without tools. That is what the skill text covers. The Go fallback stays in this launch for platforms with no ready-built binary; if Claude Code gives up first, its build cache makes quickstart or a reconnect faster.
- **No hour's wait after a failed first install.** It would block the reconnect the failure message asks for.
- **End of input:** the MCP library refuses writes once reading has ended, so the stdin stream holds back end of input until every request read from it has its reply, for at most five seconds so a long-polling call cannot keep the process alive.

## Risks / Trade-offs

- A download happens on session start without quickstart → it is the release the person installed the plugin to get, verified by checksum, in the product's own folder; skipped when the plugin is disabled.
- After the CLI's `uninstall` with the plugin still installed, the next session downloads it again → documented: remove the plugin too.
