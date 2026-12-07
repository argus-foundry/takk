# Quickstart

## From Claude Code

With the board plugin enabled, run its quickstart skill (`/takk:quickstart`).
Outside a checkout it downloads the
ready-built CLI for the plugin's version from the matching GitHub release,
checks its SHA-256 checksum and installs it as `~/.takk/bin/takk`. Rerunning
it after a plugin update replaces that binary in one step. On a platform
without a ready-built binary (anything but macOS or Linux on x86-64 or ARM64),
or if the download fails, it builds the same version with Go and keeps Go's
files in `~/.takk/go`. It never writes to `~/go`. From the takk checkout it
runs `./quickstart.sh` instead. It registers the current project and a local reviewer,
starts the service, and opens Decide. During first-run setup, a card asks whether the Claude desktop app should open the board in its built-in browser pane. Your own browser is the default. In the pane Claude can operate the board as you, which [Settings](settings.md#claude-desktop-browser-pane) explains.

Quickstart offers a one-time approval for the board MCP tools in Claude
Code. The same offer appears when a terminal checkout installs the plugin
with `./quickstart.sh --install-plugin`. Accepting adds
`mcp__plugin_takk_takk__*` to your Claude Code user allow rules. Checkout
uninstall removes the rule if quickstart added it.

Open **Getting started** and choose **Yes** or **Hell yes** to set your
preferences. You can defer the invitation and keep using the defaults.
The **Demo board** has a sample decision, FYI, action and todo.

On macOS, choose **Yes, keep it running** on the **Keep the board running
after login?** card to install a per-user launchd service. The board
reconnects as launchd takes over. In a terminal, `takk service install`
installs the same service.

If you choose **Sexy domain**, follow the setup cards’ puma-dev commands on
macOS. When the HTTPS address is ready, choose **Open on the new address**
on the completion FYI to continue your review at
[https://takk.board](https://takk.board). If you need a fresh link, run
`takk open` from your project (`/takk` or the band's **view takk board** in Claude Code, `./open.sh` in a
checkout). Add `--print` to print the one-use link instead of opening it.

Follow the last card’s example prompt to make your first post. If Claude was
open before the CLI was installed and the tools are missing, use `/reload-plugins`.

## From a checkout

On macOS or Linux with Go installed, run the same setup from the checkout.

```sh
./quickstart.sh
```

The default browser address is [http://takk.localhost:7337](http://takk.localhost:7337).
It opens Decide. If your browser needs a new review session, rerun quickstart
to get a one-use link. On macOS, the script offers to register a LaunchAgent
that starts the server at login and keeps it running. The prompt defaults to
No. `--yes` accepts setup defaults
and `--no` skips the offer. Setup skips the prompt when standard input has
no terminal. On Linux, the server runs detached.

For a headless run, use `./quickstart.sh --yes --no-browser` and open the printed
one-use link within 90 seconds. Rerunning gives you a fresh link and reuses
your setup. Pass `--no-demo` to focus the project board and skip creating the
example board.

## Preferences and server commands

Quickstart prints the path to `config.toml`. Decide saves the walkthrough
preferences there. If editing the file by hand, stop and restart the service
to apply changes. For separate session boards, register each agent session
with `takk init -session <name>` and use the printed path as `TAKK_TOKEN_FILE`
when launching it.

```sh
bin/takk status
./stop.sh
./start.sh
bin/takk demo --reset
```

`./start.sh` prints the URL and starts the installed LaunchAgent or the
detached server. The URLs printed by `./start.sh` and `bin/takk status` open
Decide. `./stop.sh` stops the server and leaves the LaunchAgent installed.
`./uninstall.sh` removes the LaunchAgent, checkout binary and any user-scoped
Claude Code plugin installed by this checkout's quickstart. It keeps board
data and configuration by default. Confirm the terminal prompt or pass
`--delete-data` to remove the local database, credentials and configuration.

The data directory, `~/.takk/data` by default, holds `server.log`, the `server.pid` runtime record,
private credentials and `board.sqlite`. Use `--data-dir /path/to/data`
consistently when working with a separate detached installation. For
`takk decide BOARD_ID` or the MCP proxy, set `TAKK_DATA_DIR` to that same
directory. `takk service status` reports launchd status, and
`takk service uninstall` removes just the LaunchAgent.

## Manual setup checklist

Build the CLI with `make build`, run `bin/takk init` in the project, and start
the service with `bin/takk serve`. To provision the local reviewer and print
a one-use browser link, run `bin/takk quickstart --no-browser`.
With Claude Code 2.1.292 or later, install the plugin at user scope with:

```sh
claude plugin install takk --marketplace argus-foundry/takk --scope user
```

Launch Claude in any project after quickstart and plugin installation.
The installed plugin finds the CLI and registers the project on the first
board tool call. For a one-session trial, run the printed
`claude --plugin-dir …` command. For Codex, see the [Codex setup](codex.md).

```sh
claude plugin uninstall takk@takk --scope user
```

Give Claude this prompt, then leave its composer empty after it finishes
posting.

> Use the board tools to post a decision titled “Choose a trial rollout.”
> Offer “Gradual rollout” and “Immediate rollout,” recommend the gradual
> option, and explain the tradeoff. Tell me the board ID and item ID after
> posting.

The band above the prompt should show one open item. Run `/takk` to confirm
the decision appears, then close the pane before trying the idle wake.
Rerun `./quickstart.sh --no-demo` to open the project board as the local
reviewer. Choose **Gradual rollout**, add a note, and click **Submit**. In
Claude Code, watch the open count drop and the answered count appear while
the answer is pending. With the composer empty and the session idle, the mod
submits a fixed hint. Claude should pull the answer, read its receipt and
acknowledge it. The answered count can clear quickly once Claude acknowledges
the answer. A second pull after acknowledgment should show no pending notice.

## Manual trial checklist

- **Claude Code band and pane (3.1).** Check open and answered counts,
  `/takk`, `/takk deferred`, and `/takk history` at regular and narrow
  terminal widths. Check that long rows remain readable and the pane exits
  cleanly.
- **Fresh Claude Code launch (3.2).** Verify tool discovery and the two board
  skills in a fresh session using the launch command quickstart prints.
- **Claude Code wake, reload and coexistence (3.3).** Stage an answer while
  the composer has unsent text, while a dialog is open, and while a prompt
  is being typed or queued near the polling tick. Check that the mod
  preserves the draft and queue and wakes after Claude becomes idle. Claude
  has no atomic submit-if-idle operation, so use repeated trials around
  that timing boundary. Reload the plugin with an answer pending, stop and
  restart the service to verify reconnect and catch-up, and repeat alongside
  the Thanx managed plugin. Watch for duplicate wakes.
- **Browser Decide.** Repeat the headless checks in the operator's browser.
  Confirm custom types show their labels, generic fields and actions, and
  markup-like text displays literally. Edit one of two queued items from
  the agent before submitting and check that the valid answer succeeds
  while the conflicting draft keeps its note. Drop the response after the
  server accepts a batch and verify that retry recovers the same receipt.
- **Codex next-pull and turn-end (3.4).** Follow the
  [Codex setup](codex.md) in a manually launched session. Answer while Codex
  is idle and verify the next pull finds the notice. Repeat with the
  turn-end instruction or hook, inspect the receipt and acknowledge it,
  then confirm the next pull is empty.

## Automated checks

Run `make e2e` to build and exercise the CLI, REST and both MCP transports
using a temporary data directory. To include the browser checks, make
Playwright available to Node, install its Chromium with
`npx playwright install chromium` using that same installation, and run
`TAKK_E2E_BROWSER=1 make e2e`. Set `NODE_PATH` if Playwright is installed
outside the checkout, and set `PLAYWRIGHT_BROWSERS_PATH` to the absolute
browser cache path if it was installed outside the test's temporary home.
Alternatively set `TAKK_E2E_CHROMIUM` to an installed Chromium executable.
