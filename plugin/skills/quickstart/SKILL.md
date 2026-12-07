---
name: quickstart
description: Set up the local board and open it in the browser.
disable-model-invocation: true
allowed-tools:
  - AskUserQuestion
  - Bash("${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" quickstart --offer-claude-permissions)
  - Bash("${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" claude-permissions allow)
  - Bash("${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" claude-permissions decline)
---

Run setup from the current project and report the result printed below.
Outside the board's own checkout, setup first installs the board CLI that
matches this plugin's version into a product folder in the user's home
directory, downloading a checksum-verified release binary, so Go is not
needed. It never writes to the user's Go folder. If setup says the CLI could
not be installed, report that message as printed. On
macOS, the **Keep the board running after login?** preference installs a
per-user login service. The checkout also provides `./quickstart.sh`,
`./start.sh`, `./stop.sh` and `./uninstall.sh`.

!`"${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" quickstart --offer-claude-permissions`

If the setup output says the board tool permission is awaiting a choice, use `AskUserQuestion` to ask whether Claude Code may use this plugin's board MCP tools without asking each time. Present **Yes (recommended)** first and **No** second. Wait for the user's answer, then run the corresponding command with Bash:

- Yes: `"${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" claude-permissions allow`
- No: `"${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" claude-permissions decline`

Finally, check that this session has the board MCP tools (`board_post`,
`board_list` and the rest, from this plugin's server; search for them if tools
load on demand). If it does not, and the server's instructions do not say the
plugin is disabled here, end your reply by telling the user to run
`/mcp`, pick this plugin's board server and choose **Reconnect**, or to restart
Claude Code. Do not run the CLI's `mcp` command yourself or reach the board
another way.
