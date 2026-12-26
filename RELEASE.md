# Release guide

Takk is released as the Go module `github.com/argus-foundry/takk`. A release is an annotated semantic version tag, such as `v1.2.0`, on a commit merged to `main`. There is no version file. The CLI and `embed.Version` read the version from the module build information, or from the linker flag shown below.

Pushing the tag runs the [release workflow](.github/workflows/release.yml), which attaches ready-built binaries and a `checksums.txt` to the tag's GitHub release. The Claude Code plugin downloads the binary from the release matching its own version.

Embedding hosts pin a tag in their `go.mod`. Checkout users run the scripts described in [checkout scripts and build targets](docs/scripts.md).

## Choose the version

Takk follows semantic versioning from 1.0. The public surfaces are the REST API, the MCP tools, the CLI and the `embed` API:

- **Major (`v2.0.0`):** a breaking change to any of those surfaces, such as a removed or renamed endpoint, MCP tool, CLI command or `embed` option, or a changed meaning that a client, agent or embedding host must act on.
- **Minor (`v1.1.0`):** new features and additive changes that need no action from consumers, such as a new endpoint, tool, option or board kind setting.
- **Patch (`v1.0.1`):** fixes that change no public surface.

The Claude Code plugin manifest in `plugin/.claude-plugin/plugin.json` carries the release version without the `v`, such as `1.2.0` for `v1.2.0`, from v1.2.0 on. Set it in every release, even one that does not change `plugin/`: the plugin installs the binary from the release matching its version, and installed plugins pick the change up on `claude plugin update`. A test fails when the manifest differs from the newest release-notes heading, and the release workflow refuses a tag that differs from the manifest.

## Release steps

Replace `vX.Y.Z` with the release version in every command.

1. **Write the release notes and set the plugin version.** In the pull request that finishes the release's work, or in a follow-up pull request, add a `### vX.Y.Z` section at the top of the release notes below and set `version` in `plugin/.claude-plugin/plugin.json` to `X.Y.Z`. In the same pull request, move the Unreleased entries in [`CHANGELOG.md`](CHANGELOG.md) under a new `[X.Y.Z]` heading with its date and compare link, and run `make site-changelog` to update the site's changelog page. Describe what changed for standalone users, plugin users and embedding hosts, and say exactly what a host must change. Make sure every OpenSpec change for the release is archived, so `openspec list` shows no active changes.
2. **Check out the release commit.** After the pull requests merge, update `main` and confirm the working tree is clean. The plugin marketplace serves `plugin/` from `main`, so plugin users see the new version as soon as it merges, and their quickstart cannot install it until the tag's release has its binaries. Finish the remaining steps promptly, or merge the version bump last.

   ```sh
   git checkout main
   git pull --ff-only
   git status --short
   ```

3. **Run the checks.** All must pass on the release commit.

   ```sh
   openspec validate --all --strict
   make build test vet
   ```

   The embedded round-trip test checks schema setup, Decide assets, human review and inbox delivery.

4. **Run the end-to-end and browser suites.** With Node, the `playwright` package on `NODE_PATH` and its Chromium and WebKit browsers installed, run the following. The browser tests are skipped without `TAKK_E2E_BROWSER=1`, so check that the output shows them passing rather than skipped.

   ```sh
   TAKK_E2E_BROWSER=1 TAKK_E2E_CLAUDE=1 make e2e
   ```

5. **Build and smoke-test the release binaries.** This is the same build the release workflow runs. It writes the four platform binaries and `checksums.txt` to `dist/`.

   ```sh
   make dist VERSION=vX.Y.Z
   (cd dist && shasum -a 256 -c checksums.txt)
   dist/takk-darwin-arm64 version
   ```

   Use the binary for your own platform. The CLI should print `takk vX.Y.Z`. Then, in a second terminal, start a throwaway server and check its health endpoint. Stop the server with Ctrl-C afterwards.

   ```sh
   TAKK_DATA_DIR="$(mktemp -d)" TAKK_PORT=7399 dist/takk-darwin-arm64 serve
   curl -si http://127.0.0.1:7399/healthz
   ```

   The response should be `204 No Content` with `X-Board-Version: vX.Y.Z`.

6. **Tag the release.** The release owner creates an annotated tag on the verified `main` commit and pushes it to the canonical repository, `github.com/argus-foundry/takk`. Use the version and a one-line summary as the message.

   ```sh
   git tag -a vX.Y.Z -m "vX.Y.Z: one-line summary"
   git push origin vX.Y.Z
   ```

7. **Check the release workflow.** Pushing the tag starts the **Release** workflow. Wait for it to pass, then check that the release has `takk-darwin-arm64`, `takk-darwin-amd64`, `takk-linux-amd64`, `takk-linux-arm64` and `checksums.txt`, and that they verify.

   ```sh
   gh run watch --repo argus-foundry/takk "$(gh run list --repo argus-foundry/takk --workflow release.yml --limit 1 --json databaseId --jq '.[0].databaseId')"
   cd "$(mktemp -d)"
   gh release download vX.Y.Z --repo argus-foundry/takk
   shasum -a 256 -c checksums.txt
   ```

   If the workflow failed after the tag was pushed, fix the cause on `main` only if the tag's commit is unaffected, then rerun it from the Actions tab with **Run workflow** and the tag. Rerunning replaces the assets.

8. **Verify module resolution.** The Go proxy can take a few minutes to see a new tag.

   ```sh
   go mod download -json github.com/argus-foundry/takk@vX.Y.Z
   ```

   The output should name the tag and show no error.

## What consumers do

### Embedding hosts

1. Read the release notes for any option or API change, and apply it.
2. Bump the module and tidy.

   ```sh
   go get github.com/argus-foundry/takk@vX.Y.Z
   go mod tidy
   ```

3. Build against the released module. `go.mod` must not contain a local `replace` directive for `github.com/argus-foundry/takk`.
4. Verify that the host's pinned build loads the Decide assets, such as `/decide` and `/decide/app.js`, and that the board database opens and migrates. Start the host against a copy of an existing data directory, not only a fresh one. `GET /healthz` should report the new version in `X-Board-Version`.

### Plugin users

Run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code. The first MCP launch fetches the binary for the new plugin version and restarts a running server on it.

### Checkout users

Update the checkout, rerun `./quickstart.sh`, then run `./stop.sh` and `./start.sh` to restart the server on the new binary. See [reinstall or upgrade from a checkout](docs/scripts.md#reinstall-or-upgrade-from-a-checkout).

### Host the service

Call `embed.New` with the host's data directory and board settings. Pass the returned server as the `http.Server` handler. Stop serving requests before calling its `Close` method.

On startup, use `Bootstrap` with stable administrator and human IDs and a human display name. Persist the returned administrator token in a host-owned file with mode 0600 and supply it to bootstrap on subsequent starts. Use the administrator token with `client.New`. To issue a human review ticket for a manual board, first grant the bootstrapped human membership in that board.

## Release notes

### v1.17.0

**This release upgrades the board database, and v1.16.0 or earlier cannot open it afterwards. Back up the board data before you upgrade.**

Todos you have not started have a **Send back** button, as actions do. A reason is required. The agent is told the todo was neither started nor done, and the card stays on the board as **Sent back** until the agent updates it, or until you start, finish or drop it.

**Items left** in Decide, and the **open** count in the Claude Code band, no longer count an action while its trigger is pending. When only those remain, Decide shows **N waiting** and the band reads **0 ready, N waiting**.

#### Back up before upgrading to v1.17.0

Each board data directory is upgraded the first time a new binary or host opens it. Back up every one you have, with everything that uses it stopped, **before** that happens.

- **Standalone `~/.takk`:** follow the steps in [the v1.15.0 backup](#back-up-before-upgrading-to-v1150) (quit sessions, stop the server, check it says **Server is stopped.**), then copy the data directory:

  ```sh
  cp -Rp ~/.takk/data ~/.takk/data-before-v1.17.0
  ```

- **A board embedded in a host such as Argus:** stop the host's daemon, then copy the data directory it passes to the board, the folder holding the board's database, including any `-wal` file. It is separate from `~/.takk`, so the standalone copy does not cover it. Do this before installing a host version that pins this release.

The copies hold board tokens, so keep them private. To roll back, stop everything that uses the board, move the upgraded data directory aside, put the copy back and run v1.16.0 (or the host version that pins it). Anything posted or answered since the upgrade is not in the copy. v1.16.0 refuses an upgraded database with `unsupported schema version` and changes nothing.

- **Plugin users** can update with `claude plugin update takk@takk` and run `/reload-plugins` in Claude Code, after the backup. Before rolling back, run `claude plugin disable takk@takk`, because a newer plugin upgrades the CLI again.
- **Checkout users** can follow the checkout upgrade steps above, after the backup.
- **Embedding hosts** must offer `send_back` on unstarted todos, and ask for an explicit outcome before resolving a sent-back todo, so it is not recorded as done by default. Open todos move to version 4 of the todo kind on startup, without changing their content or revision. Hosts that vendor the viewer need the new `app.js`, `markup.js` and `style.css`.

### v1.16.0

No database change and no breaking change.

On an action, **Done** with a note now stays Done. Response buttons no longer toggle off when pressed again, so a note can't be sent on its own by accident; use **Clear queued response** to undo. A queued card says what Submit will send, and after you send a comment the open card shows it under **You commented**.

Submitting keeps your place on the board, "Answers sent" is a floating message that moves nothing, and Decide calls attention to blocking items in the board list, beside "items left" and on their tab.

- **Plugin users** can update with `claude plugin update takk@takk` and run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** have nothing they must change. Hosts that vendor the viewer need the new `decide.html`, `app.js`, `transport.js` and `style.css` together, because `app.js` uses elements added to the page. The item list takes a new optional `include_comments=true`, which returns the caller's own sent comments; a host that proxies the list or supplies its own transport needs to pass it through to show **You commented**.

### v1.15.0

**This release upgrades the board database, and v1.14.0 or earlier cannot open it afterwards. Back up the data directory before you upgrade.**

Actions have a **Send back** button next to **Done**, for a step you cannot or will not do. It needs a reason (a note, annotation or image). The agent is told the action was not done and why, and the card stays on the board as **Sent back** until the agent updates it.

**Items left** in Decide, and the **open** count in the Claude Code band, now count only what needs you: open decisions, FYIs, actions and custom item types that are not marked quiet. Todos, tasks, quiet types, deferred and sent-back items are left out. Tab and rail counts are unchanged. Decide also opens on a board with something waiting before one that holds only todos.

#### Back up before upgrading to v1.15.0

These steps are for a standalone install. Do them before you update the plugin or the checkout. If Claude Code updates plugins automatically, do them before your next session.

1. Quit every Claude Code and Codex session that uses the board, so none restarts the server.
2. Stop the server. With the plugin's CLI, run `~/.takk/bin/takk stop`. From a checkout, run `./stop.sh`. It should print **Server is stopped.**
3. Copy the whole data directory, which keeps the database together with its `-wal` file:

   ```sh
   cp -Rp ~/.takk/data ~/.takk/data-before-v1.15.0
   ```

   If you set `TAKK_DATA_DIR` or use `--data-dir`, copy that folder instead. The copy holds your board tokens, so keep it private.
4. Upgrade as described below.

To roll back, stop the server, move the upgraded data aside and put the copy back. Anything posted or answered since the upgrade is not in the copy.

```sh
mv ~/.takk/data ~/.takk/data-v1.15.0
cp -Rp ~/.takk/data-before-v1.15.0 ~/.takk/data
```

Then run v1.14.0. From a checkout, run `git checkout v1.14.0 && ./quickstart.sh`. With the plugin, first run `claude plugin disable takk@takk`, because a v1.15.0 plugin upgrades the CLI again, then use the binary from the v1.14.0 release.

- **Plugin users** can then update with `claude plugin update takk@takk` and run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** that map action states, results or counts themselves must handle the `sent_back` item field and result and the `returned` count before they upgrade. Sent-back items are not in `open`, `ready` or `deferred`. Open actions move to version 2 of the action kind on startup, without changing their content or revision. Back up the board data directory before bumping the module to `v1.15.0`. Hosts that vendor the viewer need the new `app.js`, `transport.js` and `style.css`.

### v1.14.0

Item text and Markdown file previews in Decide render much more GitHub-style Markdown: italics, setext headings, indented code, blocks inside list items, reference links, autolinks, footnotes, alert quotes, a few attribute-free HTML tags and image links that never load remote content. The `board-usage` skill lists what renders.

Bold and `~~` strikethrough match as before. Italics have a narrow form so that code keeps its characters: a space or punctuation around them, and no other marker inside. There is no bold italic.

Some existing item text displays differently: a line of `---` or `===` directly under text makes a heading, text indented four spaces after a blank line is a code block, and backslash escapes and entities are now read. A comment or deletion drafted but not sent before the upgrade may need selecting again.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.14.0`; the REST, MCP, CLI and `embed` surfaces are unchanged and no host changes are required. Hosts that vendor the viewer must update `local-paths.js` and `markup.js` together, since `markup.js` now calls `LocalPaths.openable` and `LocalPaths.copyControl`, and take `style.css` for the new elements if they use Decide's styles.

### v1.13.1

Fixes three problems in Decide: file paths in backticks could not be opened, closing a short file preview with its "..." menu open took two presses, and a link followed by a very long run of closing brackets froze the page.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.13.1`; no host changes are required. Hosts that vendor the viewer must update `local-paths.js` and `markup.js` together, since `markup.js` now calls `LocalPaths.whole` to link backticked paths.

### v1.13.0

Item bodies and Markdown file previews render tables and other common Markdown blocks. Local file previews show the content first, with the file's details behind a "..." button, and image zoom now fills the preview's width.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.13.0`. The `LocalPaths` API is unchanged. Hosts that vendor the viewer need both `local-paths.js` and `local-paths.css`; image zoom needs `ResizeObserver`. `markup` from `markup.js` now always renders Markdown blocks, so hosts that pass it as `renderMarkdown` need no options argument. Table, quote, code and checkbox styles are in `style.css` under `.md`.

### v1.12.0

- **Decide reviewers** can preview host-served local files on desktop and mobile. Standalone boards show Copy path by default.
- **Plugin users** receive the updated Decide page after updating the plugin.
- **Embedding hosts** can set `embed.Options.LocalFilesBaseURL` and serve the metadata and raw routes on Decide's origin. [Local file configuration](docs/configuration.md#local-file-previews)

### v1.11.0

Decide shows Markdown link labels as clickable links in bodies and option summaries. This includes links in nested lists, query strings and balanced parentheses in destinations.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.11.0` to serve the updated Decide assets.

### v1.10.0

The receipt attachment API serves a size-limited image with `?variant=agent`. The response carries the media type of the returned bytes.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.10.0` and call `client.Client.GetAgentReplyImage` with the board, receipt principal, action and attachment IDs to fetch the agent copy through REST.

### v1.9.0

Decide can search every board for an item by number or text, so a reference like "need an answer on 3939" can be found without knowing the board. Use the 🔍 button in the header or press `/`.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.9.0`. The release adds `GET /api/v1/search`; a host that proxies an allowlist of API routes to Decide must allow it.

### v1.8.0

Decide saves original screenshots up to 25 MiB within the canvas limits. Receipt links serve the original image, and MCP returns an image up to 2048 pixels on its long edge and 3.5 MiB before base64 encoding.

- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.8.0` to apply the SQLite migration on startup. Framed Decide proxies must accept the 25 MiB attachment PUT body.

### v1.7.1

Decide uploads pasted screenshots in Safari when browser storage is unavailable. Draft images remain usable until the page closes or reloads.

- **Plugin users** can update to 1.7.1 with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code.
- **Checkout users** can follow the checkout upgrade steps above.
- **Embedding hosts** can bump the module to `v1.7.1` with their existing configuration.

### v1.7.0

**Paste screenshots into Decide replies.** Paste or drop images into the note field and remove individual thumbnails before sending. Decide shrinks large screenshots before uploading. The agent can retrieve the images through MCP.

- `board_receipt` lists attached images, and `board_receipt_attachment` returns one image at a time. Images are stored with their receipt and removed when covered feedback is redacted or permanently deleted.
- **Plugin users** can update with `claude plugin update takk@takk` and then run `/reload-plugins` in Claude Code. Plugin 1.7.0.
- **Embedding hosts** can bump the module to `v1.7.0` and apply the SQLite migration on startup. Framed Decide proxies must forward `PUT /api/v1/boards/{board}/items/{item}/reply-attachments/{attachment}` and `GET /api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}`. Allow a 2 MiB upload body and forward the review cookie, Origin, CSRF and revision headers. Argus proxy support is tracked separately.

### v1.6.0

**Remove sensitive text from an item's stored previous version.** Authors can redact when editing out text or after the edit, and authorized reviewers can redact the previous version from an item card in Decide.

- `board_update` and `PATCH /items/{item}` accept optional `redact_previous: true` with the current item revision. The comparison endpoint returns a redacted marker in place of the stored text.
- Redaction clears covered copies in receipts, inbox summaries and Decide drafts while preserving response IDs, outcomes and separately written feedback. Decide labels the missing comparison **Previous version redacted**.
- **Plugin users:** run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code. Plugin 1.6.0.
- **Checkout users:** pull the release and follow the checkout upgrade steps above.
- **Embedding hosts:** bump the module to `v1.6.0`. Existing settings and API calls work as before. Hosts that display comparisons directly can use the `redacted` marker when the comparison omits its snapshots.

### v1.5.0

**Decide shows what changed on an edited item.** An agent can say what it changed and why, and can reopen a decision the human already answered.

- `board_update` and `PATCH /items/{item}` accept an optional `change_note` and `reopen_answered`. `GET /items/{item}/change` returns the latest comparison. Items and snapshots carry `change_revision`, `change_unread`, `change_after_read` and, on a reopened decision, `prior_answer`. All additive. Plugin 1.5.0.
- Decide marks an edit **Changed** only if the human had read the item first, and compares the previous version with the current one. A queued draft shows **Draft needs review**. A reopened decision shows **Changed after you answered** with the earlier answer marked stale. A disabled **Submit** says why.
- Reopening a decision on an archived board unarchives it. No schema migration; rolling back to v1.4.x keeps items readable and drops the stored comparison on the next edit.
- **Plugin users:** run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action beyond the usual upgrade. New item fields are omitted when empty.

### v1.4.4

**Decide can be framed by its own origin.** A host that proxies `/decide` on its origin can show the board inside its web app.

- `/decide` now sends `frame-ancestors 'self'`. Every other page, including Settings, still sends `'none'`.
- In a frame, **Submit & close** is not offered and its shortcut submits. The return link opens in the top window and Settings in a new tab.
- No REST, MCP tool, CLI command or `embed` API change. Plugin 1.4.4.
- **Plugin users:** run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action to keep current behavior. To frame Decide, serve it on the framing page's origin and do not add an `X-Frame-Options: DENY` or stricter `frame-ancestors` header in the proxy.

### v1.4.3

**Show empty boards stays put.** The switch at the bottom of the board sidebar no longer floats over a long board list.

- No REST, MCP tool, CLI command or `embed` API change. Plugin 1.4.3.
- **Plugin users:** run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action beyond the usual upgrade.

### v1.4.2

**Clearer update messages.** `takk update` now ends with what it did, and the guidance says `/reload-plugins` where it said to restart Claude Code.

- After installing a release it prints, for example, `Updated takk v1.4.1 → v1.4.2 and restarted the server.` It says "is up to date" only when it changed nothing.
- No REST, MCP tool, CLI command or `embed` API change. Plugin 1.4.2.
- **Plugin users:** run `claude plugin update takk@takk`, then `/reload-plugins` in Claude Code.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action beyond the usual upgrade.

### v1.4.1

**Board tools on a fresh install.** The Claude Code session that runs `/takk:quickstart` for the first time now has the board tools.

- Claude Code starts the plugin's MCP server before quickstart can run and does not retry a failed one. When no CLI exists, that launch now installs the matching release (checksum-verified, in `~/.takk/bin`) and serves from it. It starts no service and creates no board data.
- `takk mcp` writes its replies before exiting when its input ends.
- If the tools are still missing, the skills now say to reconnect from `/mcp` or restart Claude Code.
- No REST, MCP tool, CLI command or `embed` API change. Plugin 1.4.1.
- **Plugin users:** run `claude plugin update takk@takk` and restart Claude Code.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action beyond the usual upgrade.

### v1.4.0

**Update notice and one-step update.** When a newer release exists, Decide and the Claude Code band say so and name one command: `~/.takk/bin/takk update`. The plugin's binary now also follows the plugin, so `claude plugin update takk@takk` and a restart are enough.

- New command `takk update` (`--check` only reports). It verifies the download, restarts the server and goes back to the previous binary if the new one does not start. A checkout gets the manual steps instead.
- The server asks GitHub's releases API at most once a day. New setting `update_check` (on by default) turns it off. Embedding hosts never check.
- New standalone REST resource `GET /api/v1/release`. No MCP or `embed` API change. Plugin 1.4.0.
- Quickstart keeps a binary newer than the plugin, and restarts an older running server when it upgrades.
- **Plugin users:** run `claude plugin update takk@takk` and restart Claude Code. No quickstart rerun.
- **Checkout users:** `git pull`, `./quickstart.sh`, `./stop.sh`, `./start.sh`.
- **Embedding hosts:** no action beyond the usual upgrade.

### v1.3.0

**A reminder to use the board when you are away.** On a Claude Code turn you did not start (a background task or sub-agent reporting back, a scheduled wakeup, a plugin or another session sending a message), the plugin may add a hint for the agent to consider the board: when its last question got no reply, or when at least 3 turns in a row have started without you and your last message is more than 5 minutes old. It never blocks a prompt, and stays quiet if the agent already posted or updated an item. See [board reminder on unattended turns](docs/plugin.md#board-reminder-on-unattended-turns).

- Two new settings, `hint.turns` (3) and `hint.away_minutes` (5), in Settings or the `[hint]` table of `config.toml`.
- Each hint is logged to `server.log` in the data directory, without message text.
- No REST, MCP, CLI or `embed` API change. Plugin 1.3.0.
- **Plugin users:** run `claude plugin update takk@takk`, restart Claude Code and run `/takk:quickstart`. Then run `~/.takk/bin/takk stop` and `/takk:quickstart` again so the server shows the new settings.
- **Embedding hosts and checkout users:** no action beyond the usual upgrade.

### v1.2.2

**Board data moves to `~/.takk/data`.** The default data directory is now `~/.takk/data` on every platform, next to the plugin's binary in `~/.takk/bin`. Previously it was `~/Library/Application Support/takk` on macOS and `~/.config/takk` on Linux. The first run of the new CLI without `--data-dir` or `TAKK_DATA_DIR` moves the old folder:

- It stops the server for it, copies it, and verifies every file and the database (integrity check and row counts).
- It keeps the old folder as `takk.moved-<date>-<time>` and prints where.
- It points an installed LaunchAgent at the new folder with its other settings, and restarts what it stopped.
- If verification fails, it keeps using the old folder for that run and says why. An interrupted move finishes on the next run.

The plugin finds the recorded CLI in either place. See [the move from the old data directory](docs/scripts.md#move-from-the-old-data-directory). Plugin 1.2.2.

- **Plugin users:** run `claude plugin update takk@takk`, restart Claude Code and run `/takk:quickstart`. Delete the printed backup folder once the board works.
- **Checkout users:** rerun `./quickstart.sh`. A LaunchAgent is updated automatically.
- **Anyone who set `TAKK_DATA_DIR` or `--data-dir`:** no change, and nothing moves.
- **Embedding hosts:** no change. `embed.New` uses the `DataDir` the host passes. Argus passes `~/.argus/takk`.

Also in v1.2.2:

- **Permission receipt:** the record of your board tool permission choice moves from `.takk-mcp-permission` in the Claude Code folder to `~/.takk/claude-permissions/`. The CLI adopts an existing receipt the next time it handles the permission. A CLI older than v1.2.2 no longer sees the choice, so it may ask again.
- **Uninstall:** `~/.takk/bin/takk uninstall [--delete-data]` removes the plugin's CLI and Go fallback folder. With data deletion it removes everything Takk created in `~/.takk`, then the folder. Checkout uninstall also removes `~/.takk/bin` and `~/.takk/go` when it uninstalls the plugin it installed, and with data deletion it removes the lock files, the `-journal` file and the move's backups as well.

Also in this release: Cmd+Enter and Ctrl+Enter submit answers on Decide even right after picking an option (#75), and the changelog is on the product site (#73).

### v1.2.1

**Fix: Decide no longer scrolls the whole page in wide layouts.** On an iPhone Duo in landscape the header scrolled away, the sidebar moved up and the action bar ended up three-quarters down the screen. The page is now one screen tall at every width: the header and action bar stay put, and the cards, sidebar and annotation panel scroll on their own. Card text no longer shows through the tab bar while it is stuck over scrolled content. No API, MCP, CLI or `embed` change.

- **Embedding hosts:** no action. Decide's assets change in `style.css`, `app.js` and the Aurora toolbar colour.
- Plugin 1.2.1 only moves the version, so that quickstart installs this binary.

### v1.2.0

**The plugin no longer needs Go or writes to `~/go`.** Each release now publishes ready-built binaries for macOS (Apple silicon and Intel) and Linux (x86-64 and ARM64) with a checksums file. The plugin's quickstart downloads the binary for its own version, checks its SHA-256 digest and installs it as `~/.takk/bin/takk`, replacing an older one in a single rename. On another platform, or when the download fails, it builds the same version with `go install`, keeping Go's paths and caches in `~/.takk/go`. The plugin's version now equals the release version, so this is plugin 1.2.0. The mod's autostart (`TAKK_AUTOSTART=1`) runs the recorded CLI instead of `takk` on PATH.

- Plugin users: run `claude plugin update takk@takk`, restart Claude Code and run `/takk:quickstart`. Then run `~/.takk/bin/takk stop` and `/takk:quickstart` again so the server runs the new binary. A `takk` that an earlier plugin installed in `~/go/bin` is no longer used once quickstart records the new one. Delete it with `rm ~/go/bin/takk` if you like.
- Checkout users and embedding hosts: no action.

### v1.1.1

**Decision option ids can be uppercase.** A decision with options `A` and `B` now posts. Ids are kept and matched exactly as posted, and `other` is still reserved in any case. A post that sets `require_alternate_note` without `recommended` is now told so. Plugin 1.0.1 carries the updated board-usage skill. A host that checks option ids itself must widen its own rule.

### v1.1.0

**Clearer first-run setup, and "kinds" become "types" wherever a person reads them.** Nothing on the wire changed: the MCP `kind` fields, the REST API, the `kinds` key in `config.toml` and the `namespace/name` form of custom types are exactly as in 1.0, so 1.0 clients, agents and plugins keep working.

- **Reworded onboarding cards.** The Sexy domain option says it needs puma-dev (a few minutes) and keeps `https://takk.board` visible. The routing options read **Per repo**, **Per session** and **Allow agents to choose**, each with a one-sentence summary. The override option says it includes telling agents which board to use and letting them select it. The address card says only "Choose the URL for your board." The wake option **Wait until I next chat with the agent** says the agent stays idle until you send it a message. The desktop pane card no longer carries the warning or a recommendation; both answers are presented as fine, and the full warning stays in Settings.
- **Allow agents to choose.** This replaces the first-run **Named boards only** option. It saves Per repo with board overrides on, so an agent that does not choose still posts to its repo's board, and it skips the "Can agents switch boards?" card, which it would make redundant. Per repo and Per session still ask that card. A fixed named board is still available in Settings (**Default board mode**, **Default board name**). No setting changed: a saved `board.mode = "named"` keeps working.
- **Item types are managed in Settings, not onboarding.** The onboarding sequence is now routing, override, wake, desktop pane, then the optional login service. Add custom types (a name and "When and how to use it") under **Item types** in Settings. A 1.0 board that was waiting on the kinds card when it upgraded moves on to the wake card; that answer is not applied.
- **New first-run card: try a different theme.** After the last preference card, an action asks you to open Settings and save another theme. It closes by itself when the saved theme changes, or you can mark it done. The first-post card follows it, then the "You're set up" FYI, and Getting started archives itself once you dismiss that.
- **"Kinds" are "types" in the interface and docs.** Decide's tabs and empty states, the Settings section (**Item types**, **Add type**, **Delete type**), the guides, the README and the site. The API calls a type a kind; the guides show `kind` only in literal API and config examples. The Settings error for a post of a turned-off type now names **Settings > Item types**.
- **Fix: changing the theme no longer makes the running server look stale.** Saving a theme in Settings made `takk quickstart`, `takk open` and the MCP launcher report "server is using earlier settings" until a restart, though a theme applies live. The theme is now excluded from that check.
- **Embedding hosts:** no action. The Settings page shows the renamed labels and the **Per repo** label for the `project` board mode.
- No plugin change.

### v1.0.0

**Takk 1.0.** From this release the REST API, MCP tools, CLI and `embed` API follow semantic versioning (see [Choose the version](#choose-the-version)). What is stable:

- **Board kinds.** Decision, FYI, Action and Todo, with per-kind guidance, custom kinds and on/off switches in Settings, and brand-free tools (`board_post`, `board_list`, `board_update`, `board_resolve` and the rest).
- **Decide.** The page where a human answers decisions with one click, reads FYIs and works actions and todos, on desktop and phone widths.
- **The Claude Code plugin.** The board band, `/takk`, the skills, and the wake that returns a human's answer to an idle session. The desktop app can open Decide in its built-in browser pane.
- **Codex support.** The board MCP server and setup for Codex ([docs/codex.md](docs/codex.md)).
- **Argus embedding.** The `embed` package serves the board and Decide inside a host, with the Settings page and review tickets opt-in.
- **The product site.** A one-page site under `docs/`, with the setup guides beside it.

Fixes in this release:

- **Plugin: no debug line in the chat when Decide opens.** Opening Decide in the desktop browser pane used to print `takk: pane visibility: displayed; browser said: ...` into the transcript every time. A successful open now says nothing at all. Only a hidden pane (press ⇧⌘B, or Ctrl+Shift+B on Windows) or a failed open shows one plain sentence. The detail that used to print is in the debug log (`claude --debug`).
- **First board posts no longer fail.** A fresh desktop session asked for demo items made eight posts and two failed. The first was a blocking action that also carried a `trigger`: the server marked it as waiting for the trigger and then refused a waiting, blocking action with a bare `invalid board operation`. A trigger on a blocking action is now only a description, and the action needs the human's attention immediately; on a non-blocking action or a todo the trigger still means the item waits. The second was a decision whose text held an unescaped double quote (`"real product"`), so the client could not parse the call and it never reached the server; the server instructions, the `board_post` description and the board-usage skill now tell agents to keep string values free of double quotes. Every post or update rejection now names the field and what is expected (for example `fields.blocking is required for kind action: true or false`), never only `invalid board operation`.
- **Plugin manifest 1.0.0**, so the plugin and the module both read 1.0. Run `claude plugin update` to pick up the quieter pane.
- No action for embedding hosts or REST clients.

### v0.14.15

- Decide: the header no longer crowds between 481 and 720 pixels wide, which covers the Claude desktop app's browser pane. It folds the queued/board totals, Back to Argus, Settings and shortcuts into the **☰** Menu button at 720 pixels and below (it was 480; the docs said 600). "0 queued · 3 boards" stays on one line and "Question 1 of 2" is no longer cut off, at every width from 320 to 1440 pixels. The phone layout (Boards drawer) is unchanged at 480 pixels and below.
- Tests: the browser layout check now covers 520 to 900 pixels with a two-decision board. The `takk open` end-to-end test stops the server it starts; its cleanup ran under a cancelled context, so each run left a `takk serve` process behind.
- No plugin change; no action for embedding hosts or REST clients.

### v0.14.14

- MCP: the project credential is now registered when a session starts, not at the agent's first board tool call, so the Claude Code band shows the board within about a second (measured: credential present 0.08s after start; before, only after the first tool call, 18s in one run). It is fail-soft: with no server it retries about once a second for two minutes, then the first tool call registers as before. Every project directory where Claude starts a session now gets a credential and project agent in the local database.
- No plugin change; no action for embedding hosts or REST clients.

### v0.14.13

- Decide: the Decisions/FYIs/Actions/Todos pill bar no longer sits on a dark rectangular block with a hard top border; the pills float on the page. A soft blurred backdrop with a faded edge appears only while the bar is stuck over scrolled content.
- No plugin change; no action for embedding hosts or REST clients.

### v0.14.12

- Decision options: `board_post`, `board_update`, `board_kinds`, the server instructions and the board-usage skill now give the exact shape of `fields.options` (`{options: [{id, label, summary, upside, downside}], recommended, reason}`) with an example. The MCP tools also accept a flat array of labels or `{label, description}` objects with `fields.recommended` and `fields.reason` beside it, and make missing ids from labels. A rejected value names the property, such as `fields.options.options[1].label is required`. REST keeps the strict shape.
- Claude Code band: a project that has not used the board yet shows "not set up for this project yet" instead of "connecting…" or "offline". The credential is still created on the first board tool call (the spec forbids creating it when a session starts), so the 18-second delay seen in one run was the agent's time to its first tool call.
- Claude desktop pane: when the pane is hidden or not open, Decide stays open in the pane and the reply says to press Cmd+Shift+B (Ctrl+Shift+B on Windows); the external browser opens only when the page fails to load, the tab is gone or the link is refused.
- Decide: the phone header and footer now apply only at 480px and narrower, so pane widths of about 600 to 900px keep the desktop header, the tab counts and the Submit buttons. The header no longer covers the board title.
- Decide: removed the "Take the recommendations" button and its Shift+R shortcut. Choosing a recommended option on a card is unchanged.
- The Claude Code plugin manifest version is now 0.3.10. No action for embedding hosts or REST clients.

### v0.14.11

- Decide: in a narrow window or pane (about 850px and under) the Decisions/FYIs/Actions/Todos tab bar no longer covers the top of the card below it, such as the "Your responses have been sent" confirmation or the empty-state card. The bar kept an offset meant for the sticky layout and was drawn lower than its place. No plugin change; no action for embedding hosts or REST clients.

### v0.14.10

- Claude desktop pane: the plugin now accepts a pane link at `localhost`, `127.0.0.1`, `*.localhost` or `*.test`, the hosts the pane loads styles and scripts from (inferred from `takk.test` loading and `takk.board` being blocked). When it refuses another host it logs the host name (never the path or ticket). The CLI still mints the pane link at `localhost` with the server's port. The Claude Code plugin manifest version is now 0.3.9. No action for embedding hosts or REST clients.

### v0.14.9

- Claude desktop pane: the pane link is now always at `localhost` with the server's real port, even with a domain, a proxy or a server certificate configured. The plugin also refuses a pane link at any other host before it touches the browser, and says the takk CLI is older than the plugin: after updating only the plugin, the older `takk` binary still hands out the `takk.board` link, which the pane cannot load. Update the binary (rerun the quickstart skill or `go install`) and restart the server. The Claude Code plugin manifest version is now 0.3.8. No action for embedding hosts or REST clients.

### v0.14.8

- Decide: the "Show empty boards" switch now sits at the bottom of the boards sidebar, above the footer bar, instead of directly under a short board list.
- Decide: the Queued responses page now says what it is: answers you have chosen but not sent yet, which agents see when you press Submit, and which you can change on their board or clear to leave the item open. No plugin change; no action for embedding hosts or REST clients.

### v0.14.7

- Claude desktop pane: Decide now opens in the pane at the server's loopback address (`http://localhost:<port>`) instead of `takk.board`. The pane blocked every style and script of the domain page, so Decide showed unstyled and never signed in; the loopback address loads fully. Your own browser still uses the domain. The one-use link and its session work at that address the same way. When the browser's tab list says it is not open, the pane counts as not open. The Claude Code plugin manifest version is now 0.3.7. No action for embedding hosts or REST clients.

### v0.14.6

- Claude Code: the desktop browser pane no longer reports success while the pane is hidden. No tool can bring the pane on screen, so when the browser's tab list says it is hidden or not open, the reply says Decide is open in the pane, to press ⇧⌘B, and also opens your browser. The sentence the browser reported is logged. When the page never loads in the pane (ticket stuck in the address bar), the log now lists each request's path and status and the first console lines, with links reduced to paths, before the tab is closed, so the cause can be read. The Claude Code plugin manifest version is now 0.3.6. No action for embedding hosts or REST clients.

### v0.14.5

- Claude Code: the desktop browser pane could not read the browser's tab list, so it never found its new tab or reused an open Decide tab. The browser names each tab's address `tabUrl`, and the reader only looked for `url`. It now reads the address from any URL-like field, keeps tabs it can identify by id even with no readable address, and reads JSON that has a line before or after it. The diagnostics log now keeps the browser's field names and masks only values. The Claude Code plugin manifest version is now 0.3.5. No action for embedding hosts or REST clients.

### v0.14.4

- Claude Code: the desktop browser pane no longer gives up with "the tab was closed" on a single missed tab listing. The check now follows the tab if the pane renumbers it after the ticket redirect, and calls it closed only after three listings in a row without it. A second press of the same open while one is running is ignored. When it still falls back, the log carries masked diagnostics (the tab-list structure and id formats, never a link, title or page text). The Claude Code plugin manifest version is now 0.3.4. No action for embedding hosts or REST clients.

### v0.14.3

- Claude Code: the band now connects within about a second of the board being ready. Before the board first answered, the plugin backed off 5, 10 and 20 seconds between checks, so a board that became ready at 6 seconds was noticed at 15 and one ready at 16 seconds at 35. It now checks every second until the first answer, shows `connecting…` for ten seconds of failed checks before `⚠ offline`, and keeps retrying. A start slower than five seconds logs how long it took, how many checks it needed and the last failure.
- Claude Code: the desktop browser pane now finds its new tab when the browser names tabs with ids that are not numbers, or lists the tab a moment late, and matches an open Decide tab by its address. If it still cannot find the tab, it logs the masked structure of the browser's replies (key names, types and id formats, never a link, title or tab content) so the real shape can be matched. The Claude Code plugin manifest version is now 0.3.3. No action for embedding hosts or REST clients.

### v0.14.2

- Claude Code: in a fresh session the band now shows a dimmed `takk board: connecting…` until the board first answers, instead of the yellow `⚠ offline` badge. It shows offline only after the first check and one retry both fail, or after any failure once the board has answered. The **view takk board** link stays available while connecting.
- Claude Code: when the desktop browser pane is turned on but cannot be used, the confirmation now says so with a short reason (for example "the page didn't load in 10 seconds"), and the reason is logged without any link. When the pane is off, nothing changes. The Claude Code plugin manifest version is now 0.3.2. No action for embedding hosts or REST clients.

### v0.14.1

- Claude Code: the band's link is now **view takk board** (it was **view board**), so it is clear which board it opens. It does the same thing.
- Claude Code: with the desktop browser pane turned on in Settings, opening it no longer trusts the browser server's "started" answer. The plugin lists the pane's tabs first (and uses your external browser if it cannot), reuses an already open Decide tab instead of adding one per click, and waits up to about ten seconds for the tab's one-use link to be consumed and the page to draw. A tab that never gets there is closed (or blanked if it cannot be closed) so no live link stays in the pane's address bar, and Decide opens in your external browser instead. The confirmation says to press ⇧⌘B to show the pane, because the plugin cannot reveal it. This does not fix Decide loading unstyled in the pane, which still needs a live probe; it makes that case fall back safely. The Claude Code plugin manifest version is now 0.3.1. No action for embedding hosts or REST clients.

### v0.14.0

- Settings: new **Open the board in the Claude desktop app's browser pane** option, off by default and shown with a warning that in that pane Claude can operate the board as you, including answering your decisions. Only an owner Decide session can change it: no MCP tool, agent token, administrator token or bare human token can. It is saved as `setup.desktop_pane` under `[setup]` in `config.toml`. Embedding hosts do not get it on their Settings page, so nothing changes for them.
- First-run setup: a new card after the wake card explains the option and its risk and recommends keeping your own browser.
- Claude Code: the desktop browser pane that v0.12.3 turned on for everyone now opens only while this setting is on. Otherwise `/takk`, `/takk open` and **view takk board** open your external browser as before, even in the desktop app. The plugin asks the CLI with the new `takk open --print --pane`, which prints a one-use review link only while the setting is on and otherwise fails with no output, so an unreadable setting means off. The link still never appears in the band, toasts, command replies or logs, and Decide consumes it on first page load. The Claude Code plugin manifest version is now 0.3.0. Action for v0.12.3 users who want the pane: turn the setting on in Settings.

### v0.13.1

- Decide layout polish. The rail's empty-boards control is now a small **Show empty boards** switch at the bottom of the rail and phone drawer (with the count of folded boards), not a row that looks like a board. **Archived boards** sits just above it.
- The **⋯** board menu moved from beside the board name to the right end of the tab row (on a phone, the right end of the name row) and now also holds **Show history** / **Hide history**. The separate history button is gone. **Show deferred (N)** only appears when the board has a deferred item, or while deferred items are shown.
- At 600 pixels and narrower, the header collapses the totals, **Back to Argus**, **Settings** and **Keyboard shortcuts** into one **☰** Menu button and keeps the board pager. Wider windows are unchanged. See [Decide](docs/decide.md).
- No API, storage or host change. The Claude Code plugin is unchanged.

### v0.13.0

- Decide folds boards with nothing open (deferred items count as open) behind a **Show N empty boards** control at the bottom of the rail and the phone drawer. The control expands them in place and is remembered per browser. The selected board, and the parent heading of any visible board, always stay. See [Decide](docs/decide.md).
- **Remove board** (⋯ next to the board name) archives a board after an inline confirmation. Archived boards leave the rail, keep their items, history and access, and are listed under **Archived boards** with **Restore**. Posting a new item to an archived board unarchives it. The Getting started board archives itself when the human closes its last card after the walkthrough.
- New `POST /api/v1/boards/{board}/archive` and `POST /api/v1/boards/{board}/unarchive` routes, `client.ArchiveBoard` and `client.UnarchiveBoard`, and the `board_unarchive` MCP tool. Archiving is limited to humans who can respond and administrators; agents and integrations get 403. Every archive and unarchive is recorded in a new `board_events` table.
- The rail dot now shows only for responses queued on open items or items that need another look. Unsent responses saved in the browser are discarded when the server's item with the same ID was created at a different time, so a fresh install no longer shows zero counts with a dot on every board.
- Hosts: boards now carry `archived` (and `archived_at` when archived), and `GET /api/v1/boards` and `board_list_boards` include archived boards marked `archived: true`. If you filter or display the board list, decide whether to show archived boards. The human session response adds `archive_host_boards`. Boards you create with an external key cannot be archived unless you set the new, additive `embed.Options.AllowArchiveHostBoards` (default false). The database migrates on start (`boards.archived_at` and `board_events`); no other host change is required.

### v0.12.3

- Claude Code: in the Claude desktop app, `/takk`, `/takk open` and **view board** now open Decide in the app's built-in browser pane. The mod gets a one-use review link from `takk open --print`, keeps it in memory and passes it only to the browser server's `preview_start` tool. Outside the desktop app, or if the browser server is missing or any step fails, it falls back to the existing external-browser open. This behavior is now opt-in: see v0.14.0. In that pane the session's model can operate the board as you. The Claude Code plugin manifest version is now 0.2.3. No action for embedding hosts or REST clients.

### v0.12.2

- Claude Code: the band now separates its parts with a dimmed bullet: `takk board: 4 open • 0 answered • view board`, or `takk board: 4 open • 0 answered • ⚠ offline` when the board is unreachable. The answered highlight and the link styling are unchanged. The Claude Code plugin manifest version is now 0.2.2. No action for embedding hosts or REST clients.

### v0.12.1

- Claude Code: the band's **view board** link is drawn as plain underlined link text, without the extra brackets Claude Code adds around a button (`takk board: 4 open 0 answered view board`). It still runs the same open path, with a fresh one-use link, and is hidden when the board is unreachable or `TAKK_PLUGIN_DISABLED` is set. The Claude Code plugin manifest version is now 0.2.1. No action for embedding hosts or REST clients.

### v0.12.0

- New `takk open` command and `./open.sh` wrapper: starts the local server if needed (launchd-aware, never a second server), mints a fresh one-use review link for the current project's board and opens it in your browser. On macOS it focuses and navigates an open Decide tab in Safari or a Chromium-family default browser instead of opening a new one, and falls back to `open`; on Linux it uses `xdg-open`. Flags: `--print`, `--board id|name`, `--data-dir`. The first tab reuse prompts for Automation permission on macOS. See [checkout scripts](docs/scripts.md#opensh).
- Claude Code: bare `/takk` now opens Decide in your browser, the same as the new `/takk open`. The read-only item snapshot that bare `/takk` showed moved to `/takk status` (`/takk deferred` and `/takk history` are unchanged, and `/takk status` now includes the open and answered counts). The band above the prompt always shows a clickable **[view board]** that runs the same open path, with a fresh one-use link and tab reuse. It is hidden when the board is unreachable and when `TAKK_PLUGIN_DISABLED` is set. The link is never put in the band or the scrollback.
- The `board-usage` skill tells agents to open the board with the CLI's `open` command and never to print or reuse the link. The plugin manifest is now 0.2.0: run `claude plugin update takk@takk` and restart Claude Code.
- `start`, `status` and quickstart output now mention `takk open`.
- No change for embedding hosts or REST clients.

### v0.11.1

- The Claude Code plugin command is now `/takk` instead of `/board` (`/takk`, `/takk deferred`, `/takk history`, `/takk status`, `/takk start`). There is no `/board` alias, so it no longer collides with other plugins.
- Upgrade: run `claude plugin update takk@takk`, then restart Claude Code. The update replaces any stale `/board` entry.
- No change for embedding hosts or REST clients.

### v0.11.0

- Boards can return to the installation default kinds list. A board whose list a host set at creation never picked up kinds the owner adds in Settings > Kinds. `PATCH /api/v1/boards/{board}/settings` with `{"follows_default": true}` removes the board's own list, so the board offers the default list: the `kinds` setting followed by every Settings kind, minus kinds turned off or deleted. Turned-off kinds stay hidden from discovery and posting, and turning one back on restores it.
- `GET /api/v1/boards/{board}/settings` now returns `{"kinds": [...], "follows_default": true|false}`. `kinds` is still the configured list including turned-off kinds, so a read-modify-write that ignores the new field behaves as before. The response to a `PATCH` has the same shape and lists the kinds the board now offers.
- Behavior change: `PATCH /api/v1/boards/{board}/settings` must send exactly one of `kinds` (a list) or `follows_default: true`. A body with neither, with `"kinds": null`, with both, or with `follows_default: false` alone now returns 400. Before, a missing or null `kinds` was stored as an empty list.
- The Go client gains `ResetBoardKinds(ctx, boardID) (BoardSettings, error)` and a `FollowsDefault bool` field on `BoardSettings`. `SetBoardSettings` still always sends an explicit list and never resets.
- **Embedding hosts:** upgrade, then for every board where you want owner-added kinds to appear, call `ResetBoardKinds` once, for example for each board you listed. Stop passing `Kinds` to `SetBoardSettings` when you create boards unless you want a fixed list. Kinds the board's old list named that the default list lacks (for example host kinds you published) disappear from the board until you publish and list them in the `kinds` setting or give the board a list again. A host that only reads `kinds` needs no change; check `follows_default` to tell pinned boards from following ones.
- No change for standalone users and no Settings control: this is API only.

### v0.10.3

- Fix board tool calls failing with "Board credential rejected, run ./start.sh or /takk:quickstart" in every project once the browser domain (`takk.board`) is active. The credential was fine: the stdio proxy sent MCP requests through the domain, and the MCP endpoint refuses any Host header other than loopback with a 403. The proxy now always uses the loopback address for MCP.
- Refusals are now reported accurately. A 401 says the running server does not accept this project's credential and how to fix it. A 403 includes the server's reason and says the credential was not the problem. Neither tells you to start a server that is already running.
- After a 401 the proxy re-reads the project's token file once and retries if it changed, and registers the project again once if this proxy process created the refused credential.
- No action for embedding hosts. Checkout users rebuild the CLI (`./quickstart.sh`) and restart Claude Code sessions, since the proxy runs inside the session.

### v0.10.2

- The Claude Code plugin's band now reads `takk board: <n> open <n> answered`, so the label names the product. The plugin manifest version is now 0.1.1.
- New opt-out: set `TAKK_PLUGIN_DISABLED` to `1`, `true` or `yes` (any case) in a Claude Code session's environment and the plugin does nothing there. The band renders nothing, the mod makes no HTTP calls and registers nothing, and `takk mcp` exposes no tools and says the board plugin is disabled. An app that launches Claude Code sessions with its own board integration can set it to keep this standalone plugin out of them. See [turning the plugin off for a session](docs/plugin.md#turning-the-plugin-off-for-a-session).
- No action for embedding hosts. Plugin users run `claude plugin update takk@takk` and restart Claude Code, and rebuild or reinstall the CLI to get the MCP behavior (checkout users rerun `./quickstart.sh`).

### v0.10.1

- Fix `bin/takk service install` and the quickstart login-service offer on macOS, which failed with `Bootstrap failed: 5: Input/output error`. The LaunchAgent plist wrote `<true></true>`, which launchd's parser rejects even though `plutil -lint` accepts it. It now writes `<true/>`.
- A failed `launchctl bootstrap` now adds a hint on how to read launchd's reason and where to allow the item in the background. See the troubleshooting list in `docs/scripts.md`.
- No action for embedding hosts. Checkout users who answered yes to the login service and saw the failure rebuild and rerun `bin/takk service install`.

### v0.10.0

- Settings has a Kinds section in place of the comma-separated kinds field, in standalone and embedded Settings. The owner can turn built-in and their own kinds on or off on every board, write when and how agents should use each kind, reset built-in guidance, add kinds and delete their own. Kinds a host publishes through the API are listed read-only. See `docs/settings.md`.
- The MCP server's initialize result now carries instructions with the core board rules and the guidance of every kind that is on, so agents get it without calling `board_kinds`. The stdio proxy relays them.
- `GET /api/v1/boards/{board}/settings` returns the board's configured kinds, including kinds the owner turned off, so a read-modify-write keeps them. Discovery and posting skip turned-off and deleted kinds, and a post of a turned-off kind returns 400.
- `PublishKind` returns 409 for a key the owner created in Settings until the owner deletes it.
- The typed client adds `ListKindSettings`, `CreateKindSetting`, `UpdateKindSetting` and `DeleteKindSetting`.
- The built-in kinds' default guidance now uses the board-usage skill's wording.

### v0.9.0

- Decide no longer has a built-in task kind or task-board key format. Embedding hosts opt in with `embed.Options.TaskBoards`, which takes the host's task kind and board external-key prefix. A board whose external key is the prefix followed by a positive integer joins the Tasks rail group, and items of the task kind appear in the Tasks tab. `embed.New` rejects an empty or invalid kind or prefix with an error wrapping `embed.ErrInvalid`.
- **Hosts must act:** a host that relied on the previous built-in values must set the option to keep the Tasks tab and group. For example, `TaskBoards: &embed.TaskBoards{Kind: "host/task", ExternalKeyPrefix: "host:task:"}` groups boards with keys such as `host:task:12`.
- Standalone Decide shows no Tasks tab or Tasks group.
- New guide for the checkout scripts and Makefile targets in `docs/scripts.md`, and this step-by-step release guide.

### v0.8.1

- The embedded Settings page shows the owner's display name and saves it in the board's `config.toml`. While `embed.Options.SettingsPage` is set, `Server.Bootstrap` keeps a saved name instead of applying `BootstrapOptions.HumanName`, so a host restart no longer overwrites it. Until the owner saves a name, the host's name applies as before.

### v0.8.0

- Embedded hosts can mount the board's own Settings page with `embed.Options.SettingsPage`. The page stores the theme and live board defaults in the host's data directory, hides standalone-only settings and can show host-owned `host.` fields from an `embed.HostSettings` backend. See `docs/settings.md`.

### v0.7.0

- The board, Decide, Settings, and onboarding share eight built-in themes plus System. Prism preserves the existing dark glass design. Ink provides higher contrast and stronger focus indicators.
- Standalone MCP can validate and install derived TOML themes. Embedded hosts can select built-in or custom themes with `embed.Options.Theme` and `Server.SetTheme`.

### v0.6.0

- All human-role credentials, including browser sessions and bearer tokens, check board visibility on every board request. Hiding a board immediately blocks new reads and responses and removes the board from Decide on refresh. A visible child remains available if it is in scope. Unhiding restores access when the credential is still valid and retains board scope and membership. Administrators and integrations retain their existing access.

### API additions in v0.5.0

- Use `GET /api/v1/events/head` or Go `Client.EventsHead` to follow changes from the current event position.
- Use `order=recent_terminal` with the items endpoint or Go `Client.ListItems` to page through finished items newest first and optionally exclude a kind.

Consumers that support older servers should probe `GET /api/v1/events/head`
with their normal event authentication before requesting `order=recent_terminal`.
Pre-v0.5.0 servers return HTTP 404 for the head endpoint and silently use the
default item order if sent the new order parameter.
