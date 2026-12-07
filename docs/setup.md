# Setup

Detailed setup for a local Takk board. For the short version, see [Getting started](../README.md#getting-started).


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

See [checkout scripts and build targets](scripts.md) for every flag, the
files each script touches, upgrades and troubleshooting. Maintainers can follow
the [release guide](../RELEASE.md).

Run `./open.sh` (or `takk open`) from your project to open Decide in your browser with a
fresh one-use link, reusing an open Decide tab on macOS. Add `--print` to print the link
instead. Run `bin/takk status` to see the review address and whether launchd
manages the server. If Decide asks for a fresh review link, run the recovery
command printed by status from the project you want to review. For headless
setup, service commands and manual provisioning, see the
[quickstart guide](quickstart.md).

Decide folds boards with nothing open behind a **Show empty boards** switch at
the bottom of the rail, and **⋯ > Remove board** archives a board you no longer
need. See
[Decide](decide.md) for the rail, archived boards and restoring them.

Open the gear in Decide to manage [Settings](settings.md). Under Item types,
turn types on or off, add your own, and write when and how agents should use
each one. Every agent receives that guidance when its MCP session starts.

## Hosted review

For a hosted single-user installation, set `listen_address` to the intended
interface IP in `config.toml` and supply `tls_cert_file` and `tls_key_file`.
Use an HTTPS hostname clients trust and verify that `/healthz` returns 204
over HTTPS. Start the service with the same data directory after restart.
Use `takk decide -origin https://boards.example 1` to mint a review link
against that service. Hosted MCP clients connect over Streamable HTTP.

## Connect an MCP client

For local stdio, run quickstart once, then configure your MCP client to run
`takk mcp` from the project. Use the full path to `bin/takk` (checkout) or `~/.takk/bin/takk` (plugin install) if the CLI is
outside PATH. The first tool call registers the project automatically.
For an existing credential, set `TAKK_TOKEN` or `TAKK_TOKEN_FILE`.

For Streamable HTTP on the local listener, use `http://127.0.0.1:7337/mcp`
or the daemon's configured port. Send a board token in the
`Authorization: Bearer …` header. Use `takk token create --help` for the
principal and grant options.

Use `board_answers` with the cursor from `board_list` to check for feedback.
Pass `wait_seconds` to wait up to 30 seconds. Use `board_receipt` for full
feedback and `board_acknowledge` after handling a notice.

