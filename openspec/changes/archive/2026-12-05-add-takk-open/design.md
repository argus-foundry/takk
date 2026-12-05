## Context

Quickstart already provisions a project, starts or reuses the server (launchd-aware through `ensureServer`), mints a one-use ticket and opens it through `internal/reviewlaunch`, which also reuses an open Decide tab on macOS by AppleScript. `open` needs the same behavior with no demo, no prompts and no setup output.

## Decisions

- **Reuse, don't copy.** `open` calls `prepareQuickstart` with the demo off and `quickstartSetup.reviewLink`. Server start, config checks and ticket minting stay in one place.
- **Tab reuse stays in `reviewlaunch`.** Its matching is the origin plus `/decide` and is covered by its injected-runner tests. It is silent on failure and falls back to `open`.
- **`--print` prints only the link** so scripts can use it. Without it, the link is printed only when no browser could be opened.
- **`--board`** resolves an id or an exact name (ignoring case) among boards the local reviewer can read, and reports ambiguity.
- **Plugin runs the CLI.** The mod reads the recorded `cli-path` (else `takk` on PATH), runs `open`, and shows only the outcome, so it never sees the link. The launcher script uses the recorded path for `open` as it does for `mcp`.
- `open.sh` is another symbolic link to `start.sh`, which dispatches on its own name.

## Risks

A first tab reuse triggers a macOS Automation prompt. Denial falls back to a new tab and is documented.
