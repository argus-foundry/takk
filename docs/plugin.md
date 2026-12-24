# Claude Code plugin

The local single-user trial setup for the Claude Code plugin.


The `plugin/` folder is a Claude Code plugin. It bundles the MCP server
configuration (`takk mcp` over stdio), the `board-usage`, `board-turn-check` and `theme-authoring`
skills, and a board mod. The mod shows a band above the prompt with open and
answered counts with a clickable **view takk board**, offers `/takk`, and wakes an
idle session when you answer. `/takk` (and its alias `/takk open`) and
**view takk board** open Decide in your browser with a fresh one-use link. In the Claude desktop app you can instead open it in the app's built-in browser pane: turn on **Open the board in the Claude desktop app's browser pane** in Settings (off by default, and offered during first-run setup). In that pane Claude can operate the board as you, including answering your decisions, so leave it off unless you want that. Use
`/takk status`, `/takk deferred` and `/takk history` to open a read-only item
snapshot. **view takk board** is hidden while the board is unreachable. Human
responses use the scoped Decide review link.

Follow the [local trial quickstart](quickstart.md) to post a decision
from a vanilla Claude Code session, answer in Decide and verify the wake.

## Board reminder on unattended turns

When a turn starts that you did not start (a background task or sub-agent
reporting back, a scheduled wakeup, a plugin or another session sending a
message), the mod may add one line of context for the agent: "Consider using
the Takk board if it makes sense to do so.", followed by the reason. It never
blocks the prompt or requires a post. It is added when:

- the agent's last reply asked you something (an AskUserQuestion call, or text
  ending with a question mark) and you have not said anything since, or
- this is at least the 3rd turn in a row without a message from you and your
  last one is more than 5 minutes old. This happens once until you speak again.

It stays quiet if the agent posted or updated a board item since your last
message. Change the two numbers in Settings (**Board reminder: turns** and
**Board reminder: minutes away**) or in `config.toml`:

```toml
[hint]
turns = 3
away_minutes = 5
```

Each reminder is logged to the debug log and, when the file exists, to
`server.log` in the data directory:

```text
2026-12-06T12:00:00.000Z Board hint: trigger=away session=<id> origin=task-notification turns=3 away_minutes=12
```

The rules are in `plugin/hooks/hint.ts`, which reads only the transcript, the
time and the two numbers.

## Session identity and credentials

One project is one agent principal (`agent-<project>`, session `default`) and
one board, using the service's default project ownership. The project name is
the project directory's name with anything but letters, digits, hyphens and
underscores replaced by hyphens, or whatever you pass to `takk init -project`.
Concurrent sessions can share the project board with separate inboxes. Run
`takk init -session <name>` for each and set `TAKK_TOKEN_FILE` to the path it
prints before launching that session. Use the same session name and file
when resuming. Sessions launched with the common project credential share
one registration and inbox.

The credential is found in this order, by both `takk mcp` and the mod:

1. `TAKK_TOKEN`, the token itself.
2. `TAKK_TOKEN_FILE`, a path to a file holding it.
3. The project file that `takk init` wrote under the data directory
   (`TAKK_DATA_DIR`, otherwise the user config directory plus `takk`).

After quickstart, the first MCP tool call in a new directory registers the
project automatically. The mod picks up the credential on its next poll.
If the server is stopped, MCP tools stay visible and work on the next call
after you start it.

Keep tokens out of tracked files. `takk init` never prints the secret and
writes only under the data directory.

## Starting the service from the mod

The mod does not start the service by default. Set `TAKK_AUTOSTART=1` in the
environment you launch Claude from, or run `/takk start`, and the mod runs
`takk serve` as a child of the session if nothing answers on the health
endpoint. The child ends with the session, so use `./quickstart.sh` when
boards should outlive it. `TAKK_PORT` moves the port the mod and proxy use,
matching the service's own port setting.

## Turning the plugin off for a session

An app that launches Claude Code sessions with its own board integration can
set `TAKK_PLUGIN_DISABLED` to `1`, `true` or `yes` (any case) in those
sessions' environment so this standalone plugin stays out of them. When it is
set:

- The band above the prompt renders nothing, including the offline warning.
- The mod makes no HTTP calls, registers no `/takk` command, starts no timer
  and never starts the service, so nothing wakes the session.
- `takk mcp` connects cleanly, exposes no tools and tells the agent the board
  plugin is disabled in this environment. It reads no credential and does not
  contact the service.

Any other value, or leaving it unset, keeps the plugin on. The band reads
`takk board: <n> open • <n> answered • view takk board` when it is on, where open counts what you can act on (not todos, quiet item types, deferred items or actions waiting on a trigger; when only those actions remain it reads `0 ready, <n> waiting`), or `takk board: connecting… • view takk board` until the board first answers.

## Updating

Run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code,
which loads the new plugin and reconnects its MCP server. You do not need to
rerun quickstart: the first MCP launch of the new plugin fetches the matching
binary in the background and restarts a running server on it (see
[the binary follows the plugin](#the-binary-follows-the-plugin)). A checkout is
different: see [reinstall or upgrade from a checkout](scripts.md#reinstall-or-upgrade-from-a-checkout).

When a newer release exists, the band adds a line such as
`takk v1.5.0 is available · run ~/.takk/bin/takk update`, and Decide shows the
same notice, which you can dismiss. `takk update` downloads and verifies the
latest release, restarts the server and, if the plugin is behind, tells you to
run `claude plugin update takk@takk` and then `/reload-plugins`.
`takk update --check` only reports.

The running server asks GitHub's releases API at most once a day and keeps the
answer in the data directory. The request carries nothing about you or your
boards. Turn it off with **Check for new releases** in Settings, or
`update_check = false` in `config.toml`.

## Where the plugin installs the CLI

The plugin's version is the takk release it installs. Quickstart downloads
`takk-<os>-<arch>` and `checksums.txt` from that GitHub release, checks the
SHA-256 digest and that the binary reports the expected version, then renames
it over `~/.takk/bin/takk`. A binary that already reports the right version is
reused. If the platform has no ready-built binary or the download fails, it
runs `go install github.com/argus-foundry/takk/cmd/takk@vX.Y.Z` with `GOPATH`,
`GOMODCACHE` and `GOCACHE` under `~/.takk/go` and moves the result into
place the same way. If Go is missing too, quickstart stops with a message
naming the release and platform. If an upgrade cannot be fetched, quickstart
warns and keeps using the installed binary. A binary newer than the plugin is
kept. An upgrade also restarts a running server on the new binary.

Other launches use the CLI path quickstart recorded, then `~/.takk/bin/takk`,
then `takk` on PATH, then a checkout's `bin/takk`. The mod's autostart uses the
recorded path too.

Claude Code starts the plugin's MCP server with the session, before you can run
quickstart. On a fresh install, when none of those CLIs exists, that launch
installs the binary itself, the same verified way, so the session you run
quickstart in already has the board tools. It does not start the service or
create board data. If the tools are still missing (for example, you were offline
when the session started), run `/reload-plugins`.

## The binary follows the plugin

When the plugin starts the MCP server and `~/.takk/bin/takk` is older than the
plugin, the launcher starts the installed binary at once and upgrades behind it:
it downloads and verifies the matching release (or builds it with Go), puts it
in place and restarts a running server. That launch keeps its old MCP process;
once the upgrade finishes, `/reload-plugins` or a new session uses the new one.

It is all or nothing. If the new binary cannot be fetched or its server does not
start, the previous binary and server stay, and the band shows one line saying
why; MCP launches leave that release alone for an hour. Details are in
`update.log` in the data directory. A stopped server stays
stopped. A checkout or other CLI that quickstart recorded is left alone, as is
everything when the plugin is turned off for the session.

To remove the plugin's CLI, run `~/.takk/bin/takk uninstall`. It stops the
server, removes a LaunchAgent that serves the data directory, removes the board
tool permission rule if setup added it, and deletes `~/.takk/bin` and
`~/.takk/go`. It keeps the board data in `~/.takk/data` (see
[the move from the old data directory](scripts.md#move-from-the-old-data-directory))
unless you pass `--delete-data` or answer yes at the prompt; then it also
deletes the data and removes `~/.takk` once it is empty. Run
`claude plugin uninstall takk@takk` to remove the plugin itself; while it stays
installed, the next session installs the CLI again.

## Rename checklist

The product name lives in `internal/brand` and the Go module path. Everything
else derives from it or is listed below. After a rename, update these by
hand. The plugin drift test covers the manifest, MCP config, env lookups,
data path, registration state keys, and mod commands.

- `plugin/.claude-plugin/plugin.json`: `name`.
- `.claude-plugin/marketplace.json`: marketplace and plugin names.
- `internal/brand/brand.go`: the literal `takk.board` hostname. Check the IANA root zone again if changing the suffix.
- `plugin/.mcp.json`: the server key.
- `plugin/scripts/board-cli.sh`: the Go module path used to find, download or install the binary. The install folder, release URL and asset names derive from it.
- `plugin/hooks/connect.ts`: the `TAKK_*` variable names (including
  `TAKK_PLUGIN_DISABLED`), the `PRODUCT` label, and the data directory name in
  the token search path.
- `plugin/hooks/register.tsx`: the autostart variable.
- `plugin/types/index.d.ts` and the `plugin: 'takk'` atoms in
  `plugin/hooks/register.tsx`: the state key.
- The product-specific commands and variables in `docs/quickstart.md` and `docs/codex.md`.
- The bootstrap `cmd/takk` path and its references in the Makefile.

Skills, tool names and the wake hint stay generic and need no change.

## Checking the plugin

`claude plugin validate plugin`, `claude plugin test plugin` and
`npx --package typescript tsc -p plugin` check the mod. TypeScript needs
the current Claude build's bundled `plugin-authoring/types/claude-code.d.ts`
under `plugin/.claude-plugin/types/claude-code/index.d.ts`. That directory is
ignored by git.
`make build test vet` covers the command line tool and the files the plugin
depends on.
