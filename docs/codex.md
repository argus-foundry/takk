# Using the board from Codex

Codex uses the board over MCP and checks for answers by pulling. There is no
wake-up: an idle Codex session finds an answer the next time it checks. The
steps below change your own Codex configuration, so do them yourself once you
are ready. Nothing in this repository edits it.

## 1. Run the service and register the project

```sh
takk serve                 # leave running
cd /path/to/your/project
takk init                  # writes the project credential under the data dir
```

## 2. Add the MCP server

Add this to `~/.codex/config.toml`, or use `codex mcp add` with the same
command. `takk mcp` finds the project credential from the directory Codex
starts in. To use an explicit token instead, add `TAKK_TOKEN` or
`TAKK_TOKEN_FILE` under `env`.

```toml
[mcp_servers.takk]
command = "takk"
args = ["mcp"]
```

If the Claude Code plugin installed the CLI, it is at `~/.takk/bin/takk`,
which is not on PATH. Use its absolute path, such as
`/Users/you/.takk/bin/takk`, for `command` and in the commands above.

Start Codex from the project directory, where `takk init` ran. Codex then
lists the `board_*` tools.

To approve calls from this server without per-call prompts, optionally add
`default_tools_approval_mode = "approve"` under `[mcp_servers.takk]` in that
same file. See the [Codex MCP configuration reference](https://learn.chatgpt.com/docs/extend/mcp?surface=cli#other-configuration-options).

## 3. Install the skills

Copy the two skill folders into a Codex skills directory, for example
`~/.codex/skills/`:

- `plugin/skills/board-usage`
- `plugin/skills/board-turn-check`

They contain no product name and need no edits. If your Codex build does not
load skills, paste the contents of both files into `AGENTS.md` for the project.

## 4. Check for answers at the end of every turn

The skill teaches the agent to call `board_answers`, read what it finds with
`board_receipt`, act, and then call `board_acknowledge`. To make that happen
without relying on the model remembering, add a standing instruction to the
project's `AGENTS.md`:

```markdown
At the end of every turn in a session where you posted a board item, follow
the board-turn-check skill. If it finds no answers, say nothing about it.
```

Where your Codex version supports a turn-end hook, point it at the same
instruction. A hook only needs to ask the agent to run that check. It must not
call `board_acknowledge` itself, because acknowledging belongs after the agent
has acted.

## What to expect

- Answers wait in the inbox until acknowledged, so a session that was idle or
  restarted still gets them on its next pull.
- `board_answers` returns immediately by default. `wait_seconds` (at most 30)
  holds the call open for a new answer, which suits a session with nothing else
  to do. Codex times out long tool calls, so keep it short.
- Waking a Codex session that is not running is out of scope.
