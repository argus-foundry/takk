# Checkout scripts and build targets

A checkout ships five scripts at its root and a small Makefile. The scripts set up and run a personal board from the checkout on macOS or Linux. The Makefile targets build and check the code.

## Overview

| Script | Runs | Purpose |
| --- | --- | --- |
| `./quickstart.sh` | `bin/takk quickstart --offer-service` | Build the CLI, set up the board and open Decide |
| `./open.sh` | `bin/takk open` | Open Decide for this project in your browser |
| `./start.sh` | `bin/takk start` | Start the local server and print its address |
| `./stop.sh` | `bin/takk stop` | Stop the local server |
| `./uninstall.sh` | `bin/takk uninstall` | Remove the checkout installation |

`start.sh` is the only launcher script. `open.sh`, `stop.sh` and `uninstall.sh` are symbolic links to it. The script reads its own name, drops `.sh` and runs that command on the binary that `bin/.quickstart-cli` points to. It passes every argument through to the command.

Each script finds the checkout from its own path, so you can run it from any directory.

## What the scripts touch on disk

- **Checkout `bin/`:** `bin/takk` is the CLI binary. `bin/.quickstart-cli` is a symbolic link to `takk` that marks a checkout installed by quickstart. `bin/.quickstart-plugin` records the Claude Code configuration directory when quickstart installed the plugin.
- **Data directory:** By default this is `~/.takk/data` on every platform. `--data-dir DIR` or `TAKK_DATA_DIR` moves it. When a LaunchAgent is installed and neither is set, the commands use the LaunchAgent's data directory. See [the move from the old location](#move-from-the-old-data-directory).
- **Data directory contents:** `board.sqlite` and its `-wal` and `-shm` files hold the boards. `config.toml` holds settings. `tokens/` holds project agent credentials and `local/` holds the local reviewer credential. `cli-path` records the CLI that quickstart last ran. `server.pid` identifies the running server and `server.log` collects its output. `serve.lock` and `quickstart.lock` keep two servers or lifecycle commands from running at once. Custom themes live in `themes/`.
- **LaunchAgent (macOS only):** `~/Library/LaunchAgents/io.argus-foundry.takk.plist`, with the label `io.argus-foundry.takk`. It runs the checkout's `bin/takk serve` at login with the chosen data directory.
- **Claude Code (optional):** the plugin installed at user scope, and a `mcp__plugin_takk_takk__*` allow rule in your Claude Code user settings if you accepted the board tool permission. Quickstart records the choice in `~/.takk/claude-permissions/`, one receipt per Claude Code configuration directory, so uninstall removes only a rule it added. A CLI older than v1.2.2 kept this receipt as `.takk-mcp-permission` in the Claude Code configuration directory; the new CLI moves it the next time it handles the permission.

## `quickstart.sh`

Quickstart builds the CLI and then runs `bin/takk quickstart --offer-service` with your arguments.

1. It checks that `go` is on PATH. Without Go it prints an install hint and exits with status 1.
2. It builds `./cmd/takk` into a temporary file under `bin/`, then moves it over `bin/takk` and points `bin/.quickstart-cli` at it. A running server keeps the binary it started with.
3. It registers the current directory as a project and provisions the local reviewer. The project name is the directory name with anything but letters, digits, hyphens and underscores replaced by hyphens.
4. It starts the server, or reuses a server already running for the same data directory. The default address is `http://takk.localhost:7337`.
5. It creates the **Demo board** with four example items unless you pass `--no-demo`, and the **Getting started** board.
6. On macOS, at an interactive terminal, it asks **Keep the board running after login with launchd? [y/N]** when no LaunchAgent is installed. The answer defaults to No.
7. It prints the next-step commands and opens Decide in your browser, or prints a one-use review link.

### Flags

All flags work with one or two leading dashes.

| Flag | Effect |
| --- | --- |
| `--yes` | Accept the defaults without prompting. Skips the LaunchAgent question, which leaves no service installed. |
| `--no` | Skip the LaunchAgent offer. Cannot be combined with `--yes`. |
| `--no-browser` | Print the one-use review link instead of opening a browser. Open it within 90 seconds. |
| `--no-demo` | Open the project board without creating the demo board. |
| `--install-plugin` | Install the Claude Code plugin at user scope with the `claude` CLI, then offer the board tool permission rule. |
| `--data-dir DIR` | Use `DIR` as the data directory. |
| `--offer-claude-permissions` | For the Claude Code quickstart skill. Reports that the skill should ask about the board tool permission. |
| `--offer-service` | Allow the LaunchAgent offer. The script always passes it. |

Quickstart takes no positional arguments. Without `--install-plugin` it prints the `claude plugin install` command and a one-session `claude --plugin-dir` command when the `claude` CLI is available.

### Examples

```sh
./quickstart.sh                          # interactive setup
./quickstart.sh --yes --no-browser       # headless setup that prints a review link
./quickstart.sh --no-demo --no-browser   # a fresh review link for this project
./quickstart.sh --install-plugin         # also install the Claude Code plugin
```

## `start.sh`

`./start.sh` starts the server for the data directory and prints `Open Decide at <address>`.

- With a LaunchAgent installed for that data directory, it starts the LaunchAgent.
- Otherwise it starts `bin/takk serve` as a detached process that logs to `server.log`. If a server is already running, it reuses it.
- The detached server requires `listen_address = 127.0.0.1` in `config.toml`. Use `bin/takk serve` directly for other addresses.

Flags: `--data-dir DIR`.

Without `bin/.quickstart-cli`, the script prints **Run ./quickstart.sh to build and set up the checkout.** and exits with status 1.

## `open.sh`

`./open.sh` (or `takk open` on any installed CLI) opens Decide for the current project's board in your browser. Run it from the project.

1. It provisions the project the way quickstart does, without the demo board, and starts the server or reuses the running one. With a LaunchAgent installed for the data directory it starts the LaunchAgent, so it never leaves a second server running.
2. It mints a fresh one-use review link for the project's board.
3. It opens the link. On macOS, if a Decide tab for the same address is already open in Safari or in your default browser (Chrome, Arc, Brave or Edge), that tab is focused and navigated to the board instead of a new tab opening. Otherwise, or if scripting is unavailable or denied, it runs `open`. On Linux it runs `xdg-open` when a display is available.

If no browser can be opened, for example over SSH, it prints the link and you open it within 90 seconds.

| Flag | Effect |
| --- | --- |
| `--print` | Print the one-use link, and nothing else, instead of opening it. |
| `--board ID\|NAME` | Focus a board by id, or by exact name ignoring case, instead of the project's board. It must be a board the local reviewer can read. |
| `--data-dir DIR` | Use `DIR` as the data directory. |

`open` takes no positional arguments. In Claude Code, `/takk open` runs the same command.

**Tab reuse and macOS permissions.** The first time tab reuse talks to your browser, macOS asks whether your terminal (or Claude Code) may control it. Choose **OK** to allow tab reuse. If you choose **Don't Allow**, `open` still works and opens a new tab each time. To change the choice later, open System Settings > Privacy & Security > Automation and turn the browser on under the terminal's entry.

## `stop.sh`

`./stop.sh` stops the server for the data directory and prints **Server is stopped.** It stops the LaunchAgent's server if one is installed for that data directory, but leaves the LaunchAgent installed, so it starts again at the next login or `./start.sh`. To remove only the LaunchAgent, run `bin/takk service uninstall`.

Flags: `--data-dir DIR`.

Without `bin/.quickstart-cli`, the script prints **No checkout installation found.** and exits with status 0.

## `uninstall.sh`

`./uninstall.sh` removes the checkout installation.

1. It stops the server and removes the LaunchAgent if it serves this data directory.
2. It uninstalls the Claude Code plugin if this checkout's quickstart installed it, and removes the board tool permission rule if quickstart added it.
3. It deletes `bin/takk` and `bin/.quickstart-cli`. If it uninstalled the plugin, it also deletes the plugin's CLI in `~/.takk/bin` and its Go fallback folder `~/.takk/go`.
4. It keeps board data unless you choose to delete it.

| Flag | Effect |
| --- | --- |
| `--delete-data` | Also delete board data and configuration without asking. |
| `--data-dir DIR` | Uninstall for `DIR` instead of the default data directory. |

### Keep or delete board data

At an interactive terminal without `--delete-data`, uninstall asks **Delete board data and local configuration in DIR? [y/N]**. The answer defaults to No. Without a terminal, it keeps the data.

- **Keep data:** answer No or press Enter. Uninstall prints where the data stays. A later `./quickstart.sh` reuses it.
- **Delete data:** answer `y` or pass `--delete-data`. Uninstall removes `board.sqlite` and its `-wal`, `-shm` and `-journal` files, `config.toml`, `tokens/`, `local/`, `cli-path`, `server.pid`, `server.log` and both lock files, plus any backups the move from the old data directory kept. It keeps any custom `themes/`. For the default data directory it then forgets declined board tool permission choices and removes `~/.takk/data` and `~/.takk` if nothing else is left in them; a custom data directory stays.

Uninstall refuses to run unless the binary is the checkout's `bin/takk` and `bin/.quickstart-cli` points at it, or is the plugin's `~/.takk/bin/takk` (see [the plugin guide](plugin.md)). If the LaunchAgent runs this checkout's binary with a different data directory, uninstall stops and names that directory. Rerun with `--data-dir` set to it.

Without `bin/.quickstart-cli`, the script prints **No checkout installation found.** and exits with status 0.

## Other CLI commands for a checkout

The scripts wrap commands you can also run on `bin/takk` directly. Run `bin/takk --help` for the full list.

- `bin/takk open` opens Decide in your browser (see `open.sh`).
- `bin/takk status` reports whether the server runs, its PID, whether launchd manages it, and the Decide address.
- `bin/takk service install|uninstall|start|stop|status` manages the macOS LaunchAgent. On Linux it explains that launchd is macOS-only.
- `bin/takk demo --reset` removes the demo board and its items.

## Reinstall or upgrade from a checkout

1. Update the checkout, for example with `git pull`.
2. Run `./quickstart.sh`. It rebuilds `bin/takk` in place and reuses your data, credentials and project registration. Pass `--no-demo --no-browser` if you only want the rebuild and a review link.
3. Run `./stop.sh` and then `./start.sh` so the server runs the new binary. A checkout build carries no release number for quickstart to compare, so it may reuse the running server. A LaunchAgent points at the same `bin/takk` path, so it picks up the new binary on that restart.

`bin/takk update` prints these steps. It does not change a checkout.

To start completely fresh, run `./uninstall.sh --delete-data` and then `./quickstart.sh`.

The Claude Code plugin updates separately: run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code. The plugin's hooks and band come from the plugin, but its MCP server is `bin/takk mcp`, so rerun `./quickstart.sh` too when a release changes MCP behavior.

## Keeping the plugin out of a session

Set `TAKK_PLUGIN_DISABLED` to `1`, `true` or `yes` (any case) in the environment a Claude Code session launches with, and the board plugin does nothing in it: no band, no hooks activity and no board tools. An app that launches Claude Code sessions with its own board integration can set it so this standalone plugin stays out of those sessions. Details are in the [plugin guide](plugin.md#turning-the-plugin-off-for-a-session).

## Troubleshooting

- **Go is missing:** `quickstart.sh` prints **Go is required.** Install Go from [go.dev/dl](https://go.dev/dl/) and rerun it. `start.sh`, `stop.sh` and `uninstall.sh` do not need Go once `bin/takk` exists.
- **Port in use:** the detached server exits and the command reports **server exited during startup. Check …/server.log**. The log shows the bind error. Stop the other process, or set `port = 7338` in `config.toml`, or export `TAKK_PORT=7338` for a one-off run. With a LaunchAgent, change `config.toml`, then run `bin/takk service uninstall` and `bin/takk service install` so launchd uses the new settings.
- **Settings changed while the server runs:** commands report **server is using earlier settings** or **the launchd server is using different settings**. Run `./stop.sh` and then `./start.sh`, or reinstall the LaunchAgent as above.
- **Stale `bin/.quickstart-cli`:** if `bin/takk` was deleted or renamed, the link points at nothing. `start.sh` then asks you to run quickstart, and `stop.sh` and `uninstall.sh` report **No checkout installation found.** even if a server or LaunchAgent remains. Run `./quickstart.sh` to rebuild the binary and repair the link, then run the script again. To remove only the link, delete `bin/.quickstart-cli`.
- **Uninstall says to run it through `uninstall.sh`:** `bin/takk uninstall` works only on the checkout binary that quickstart installed. Run `./quickstart.sh` first if you built `bin/takk` with `make build`.
- **Decide asks for a fresh review link:** run `./open.sh` from the project. Use `./open.sh --print` to print the link and open it within 90 seconds.
- **`open` opens a new tab every time on macOS:** tab reuse needs Automation permission for your browser (see `open.sh` above), and a default browser of Safari, Chrome, Arc, Brave or Edge. Other browsers always get a new tab.
- **`open` prints a link instead of opening a browser:** no display was found (an SSH session, or no `DISPLAY` or `WAYLAND_DISPLAY` on Linux). Open the printed link from a browser on this machine within 90 seconds.
- **`service install` fails with `Bootstrap failed: 5: Input/output error`:** launchd refused the LaunchAgent and gives no reason. Read its reason with `log show --last 5m --predicate 'eventMessage CONTAINS[c] "io.argus-foundry.takk"'`. If the board was already running, it keeps running detached, and `bin/takk service install` can be retried. Installing stops a detached server for the same data directory, loads the LaunchAgent, and starts the detached server again if the load fails.
- **launchd blocks the LaunchAgent:** open System Settings > General > Login Items & Extensions and turn the entry on under **Allow in the Background**, then rerun `bin/takk service install`.
- **Anything else:** read `server.log` in the data directory and run `bin/takk status`.

## launchd integration test

`TAKK_LAUNCHD_TEST=1 go test ./internal/service -run TestLaunchdAcceptsPlist -v` runs only on macOS. It writes the generated LaunchAgent plist under a throwaway `local.takk-test.<random>` label that runs `/usr/bin/true`, bootstraps it into your `gui/<uid>` launchd domain and boots it out afterwards. It never touches `~/Library/LaunchAgents` or the real service label. Without the variable the test is skipped.

## Makefile targets

| Target | Command | Purpose |
| --- | --- | --- |
| `make` or `make build` | `go build -o bin/takk ./cmd/takk` | Build the CLI into `bin/`. The file name comes from `go run ./cmd/takk --version`. It does not create `bin/.quickstart-cli`. |
| `make site-changelog` | `go test ./internal/changelog -run TestSitePage -count=1 -args -update` | Rewrite the site's changelog page, `docs/changelog.html`, from `CHANGELOG.md`. `make test` fails while the page is out of date. |
| `make test` | `go test ./...` | Run the unit and integration tests. |
| `make vet` | `go vet ./...` | Run the Go vet checks. |
| `make e2e` | `go test -tags=e2e -count=1 -v -timeout 30m ./e2e ./cmd/takk` | Run the end-to-end tests. They build the CLI and start real servers on free ports. |
| `make site-demo` | `go test ./internal/api -run TestSiteDemo -count=1 -args -update-site-demo` | Rebuild the product site's board demo in `docs/site/demo/` from the current Decide page and responses captured from a real service. `make test` fails while the demo is out of date. |

The Chromium tests in `make e2e` are skipped unless `TAKK_E2E_BROWSER=1`. They need Node with the `playwright` package on `NODE_PATH` and a Chromium build Playwright can launch. Set `TAKK_E2E_CHROMIUM` to a browser executable to override Playwright's choice, and `TAKK_E2E_SCREENSHOTS` to a directory to save screenshots.

Set `TAKK_E2E_CLAUDE=1` to also run the first-install test. It needs the `claude` CLI, installs the plugin into a temporary home and runs one session against local stand-ins for the Anthropic API and the release download, so it uses no account or network.

Before committing, run `openspec validate --all --strict` and `make build test vet`.

## Move from the old data directory

Before v1.2.2 the default data directory was `takk` in the user configuration directory: `~/Library/Application Support/takk` on macOS and `~/.config/takk` on Linux. The first time a v1.2.2 or later CLI runs without `--data-dir` or `TAKK_DATA_DIR`, it moves that folder to `~/.takk/data`:

1. It stops the server for the old folder, whether launchd or a detached process runs it.
2. It copies the folder and checks that every file matches and that the database passes SQLite's integrity check with the same row count in every table.
3. It renames the old folder to `takk.moved-<date>-<time>` next to where it was, and puts the copy in place.
4. It points an installed LaunchAgent at the new folder, keeping its port and other settings, and restarts whatever it stopped.

It prints the backup's path. Delete the backup once the board works; `./uninstall.sh --delete-data` also removes it. If the copy cannot be verified, the CLI leaves the old folder in place, uses it for that run and says why, and other commands wait an hour before trying again (quickstart always retries). If the move is interrupted, the next run finishes it. If the old folder reappears after an interrupted move, for example because the LaunchAgent started at login, the CLI keeps it as `takk.reappeared-<date>-<time>` and finishes from the verified copy. A CLI older than v1.2.2 still uses the old location, so update every copy you run.

