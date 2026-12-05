# takk

A decision board for long-running AI agents

## Getting started

In Claude Code, run the board plugin’s `/takk:quickstart` skill. It sets up the
service and opens Decide on **Getting started**. Answer **Yes** or **Hell yes**
to choose your preferences, or defer the card and start with the defaults.

From a checkout on macOS or Linux, run the same setup with Go installed.

```sh
./quickstart.sh
```

Quickstart starts the local service, opens the sample and setup boards, and
gives you a one-use link if the browser is unavailable. On macOS, accept the
`./quickstart.sh` prompt or the **Keep the board running after login?** card
to install a per-user launchd service. The terminal prompt defaults to No.

- `./start.sh` starts the service and prints its URL. Open that address to reach Decide.
- `./stop.sh` stops the service. An installed LaunchAgent stays available for the next start.
- `./uninstall.sh` removes the checkout installation and keeps board data by default.

See [checkout scripts and build targets](docs/scripts.md) for every flag, the
files each script touches, upgrades and troubleshooting. Maintainers can follow
the [release guide](RELEASE.md).

Run `./open.sh` (or `takk open`) from your project to open Decide in your browser with a
fresh one-use link, reusing an open Decide tab on macOS. Add `--print` to print the link
instead. Run `bin/takk status` to see the review address and whether launchd
manages the server. If Decide asks for a fresh review link, run the recovery
command printed by status from the project you want to review. For headless
setup, service commands and manual provisioning, see the
[quickstart guide](docs/quickstart.md).

Decide folds boards with nothing open behind a **Show empty boards** switch at
the bottom of the rail, and **⋯ > Remove board** archives a board you no longer
need. See
[Decide](docs/decide.md) for the rail, archived boards and restoring them.

Open the gear in Decide to manage [Settings](docs/settings.md). Under Kinds,
turn kinds on or off, add your own, and write when and how agents should use
each one. Every agent receives that guidance when its MCP session starts.

## Make your own theme

In Claude Code, use `/takk:theme-authoring` or open **Make your own with your agent** in Settings and copy the prompt. Describe the look you want. The agent can validate its design, install it, and set it as the active theme if you ask. Find the installed style alongside the built-ins in Settings.

You can also create a `themes/reading-room.toml` file in the data directory. Use a lowercase filename with letters, digits, or hyphens. Keep the filename to preserve the selection when changing the display name.

```toml
name = "Reading room"
extends = "bookish"

[tokens]
surface = "#fff8eb"
ink = "#38261c"
accent = "#754326"
body = "serif"
card-space = "24px 30px"
```

The theme inherits every token you omit. Reload Settings or the board after changing the file. Settings shows validation errors and contrast warnings. Use the `theme_schema` MCP tool for the complete token reference and safe font stacks.

## API reference

See the [REST v1 contract](internal/api/README.md) for board setup, posting,
response batches, and replay.

## Hosted review

For a hosted single-user installation, set `listen_address` to the intended
interface IP in `config.toml` and supply `tls_cert_file` and `tls_key_file`.
Use an HTTPS hostname clients trust and verify that `/healthz` returns 204
over HTTPS. Start the service with the same data directory after restart.
Use `takk decide -origin https://boards.example 1` to mint a review link
against that service. Hosted MCP clients connect over Streamable HTTP.

## Connect an MCP client

For local stdio, run quickstart once, then configure your MCP client to run
`takk mcp` from the project. Use the full path to `bin/takk` if the CLI is
outside PATH. The first tool call registers the project automatically.
For an existing credential, set `TAKK_TOKEN` or `TAKK_TOKEN_FILE`.

For Streamable HTTP on the local listener, use `http://127.0.0.1:7337/mcp`
or the daemon's configured port. Send a board token in the
`Authorization: Bearer …` header. Use `takk token create --help` for the
principal and grant options.

Use `board_answers` with the cursor from `board_list` to check for feedback.
Pass `wait_seconds` to wait up to 30 seconds. Use `board_receipt` for full
feedback and `board_acknowledge` after handling a notice.

## Claude Code plugin (local single-user trial)

The `plugin/` folder is a Claude Code plugin. It bundles the MCP server
configuration (`takk mcp` over stdio), the `board-usage`, `board-turn-check` and `theme-authoring`
skills, and a board mod. The mod shows a band above the prompt with open and
answered counts with a clickable **view takk board**, offers `/takk`, and wakes an
idle session when you answer. `/takk` (and its alias `/takk open`) and
**view takk board** open Decide in your browser with a fresh one-use link. In the Claude desktop app you can instead open it in the app's built-in browser pane: turn on **Open the board in the Claude desktop app's browser pane** in Settings (off by default, and offered during first-run setup). In that pane Claude can operate the board as you, including answering your decisions, so leave it off unless you want that. Use
`/takk status`, `/takk deferred` and `/takk history` to open a read-only item
snapshot. **view takk board** is hidden while the board is unreachable. Human
responses use the scoped Decide review link.

Follow the [local trial quickstart](docs/quickstart.md) to post a decision
from a vanilla Claude Code session, answer in Decide and verify the wake.

### Session identity and credentials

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

### Starting the service from the mod

The mod does not start the service by default. Set `TAKK_AUTOSTART=1` in the
environment you launch Claude from, or run `/takk start`, and the mod runs
`takk serve` as a child of the session if nothing answers on the health
endpoint. The child ends with the session, so use `./quickstart.sh` when
boards should outlive it. `TAKK_PORT` moves the port the mod and proxy use,
matching the service's own port setting.

### Turning the plugin off for a session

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
`takk board: <n> open • <n> answered • view takk board` when it is on, or `takk board: connecting… • view takk board` until the board first answers.

The hooks and band come from the plugin, and the MCP behavior comes from the
`takk` binary, so update both: run `claude plugin update takk@takk` and restart
Claude Code, then rebuild or reinstall the CLI (for a checkout, rerun
`./quickstart.sh`).

### Rename checklist

The product name lives in `internal/brand` and the Go module path. Everything
else derives from it or is listed below. After a rename, update these by
hand. The plugin drift test covers the manifest, MCP config, env lookups,
data path, registration state keys, and mod commands.

- `plugin/.claude-plugin/plugin.json`: `name`.
- `.claude-plugin/marketplace.json`: marketplace and plugin names.
- `internal/brand/brand.go`: the literal `takk.board` hostname. Check the IANA root zone again if changing the suffix.
- `plugin/.mcp.json`: the server key.
- `plugin/scripts/board-cli.sh`: the Go module path used to find or install the binary.
- `plugin/hooks/connect.ts`: the `TAKK_*` variable names (including
  `TAKK_PLUGIN_DISABLED`), the `PRODUCT` label, and the data directory name in
  the token search path.
- `plugin/hooks/register.tsx`: the autostart variable and CLI command.
- `plugin/types/index.d.ts` and the `plugin: 'takk'` atoms in
  `plugin/hooks/register.tsx`: the state key.
- The product-specific commands and variables in this README, `docs/quickstart.md` and `docs/codex.md`.
- The bootstrap `cmd/takk` path and its references in the Makefile.

Skills, tool names and the wake hint stay generic and need no change.

### Checking the plugin

`claude plugin validate plugin`, `claude plugin test plugin` and
`npx --package typescript tsc -p plugin` check the mod. TypeScript needs
the current Claude build's bundled `plugin-authoring/types/claude-code.d.ts`
under `plugin/.claude-plugin/types/claude-code/index.d.ts`. That directory is
ignored by git.
`make build test vet` covers the command line tool and the files the plugin
depends on.
