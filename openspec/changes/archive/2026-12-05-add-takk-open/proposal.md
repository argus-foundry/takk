## Why

Opening Decide for a standalone install takes `./quickstart.sh`, which does a full setup, or `./quickstart.sh --no-demo --no-browser`, which prints a link that expires in 90 seconds. People and agents need one easy command to open Decide.

## What Changes

- New `takk open` command and `./open.sh` wrapper. It starts or reuses the server, mints a fresh one-use review link for the project's board through the quickstart provisioning path, and opens it. Flags: `--print`, `--board`, `--data-dir`.
- Tab reuse on macOS (existing browser handoff) and `xdg-open` on Linux.
- Claude Code plugin: `/takk open` runs the CLI's open path. The plugin pane hint names `/takk open`. The plugin manifest version is bumped.
- The `board-usage` skill tells agents to open the board with the CLI, never to print or reuse the link.
- Start, status and quickstart output mention `takk open`.

## Capabilities

### Modified Capabilities

- `easy-quickstart`: adds the open command requirement.
- `answer-delivery`: the plugin command set gains `open`.

## Impact

`cmd/takk/open.go`, `cmd/takk/main.go`, `cmd/takk/quickstart.go`, `open.sh`, `plugin/`, README, `docs/scripts.md`, `docs/quickstart.md`, `RELEASE.md`.
