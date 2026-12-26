# Changelog

What changed in each Takk release, newest first. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and Takk uses [semantic versioning](https://semver.org/) from 1.0. Upgrade steps for hosts and checkout users are in the [release guide](https://github.com/argus-foundry/takk/blob/main/RELEASE.md).

## [Unreleased]

## [1.17.0] - 2026-12-26

Before you upgrade: **this release upgrades the board database**, and v1.16.0 or earlier cannot open it afterwards, so [back up the data directory](https://github.com/argus-foundry/takk/blob/main/RELEASE.md#back-up-before-upgrading-to-v1170) first.

### Added

- Todos you have not started have **Send back** too, working as it does on actions: a reason is required, the agent is told the todo was neither started nor done, and the card stays as **Sent back**. If you change your mind, start, finish or drop it.

### Changed

- "Items left" in Decide, and the "open" count in the Claude Code band, no longer count an action while its trigger is pending. When that leaves zero, Decide says **N waiting** and links to those actions, and the band reads **0 ready, N waiting**.

## [1.16.0] - 2026-12-25

### Added

- A card says what Submit will send, such as **Done, with your note** or **Comment only · stays open**, with **Clear queued response** beside it.
- After you send a comment, the open card shows it under **You commented**, also after a reload. Hosts and API clients can list their own with `include_comments=true` on the item list.
- Decide calls attention to blocking items. Boards that have one are marked with a count in the board list, the selected board shows **N blocking** beside "items left" and jumps to the first one, its tab is marked, and on a phone the board picker says when another board is blocked.

### Changed

- Submitting in Decide keeps your place: the card you are on stays put instead of the board jumping to the top. If you submitted that card, the next unanswered one takes over.
- "Answers sent" is now a floating message that moves nothing. A failed send stays up until you act, with **Show item** to go to the first item that needs another look.
- Blocking items that arrive while Decide is open are listed first in their tab, like those already there when it loads.

### Fixed

- Pressing **Done** (or any other response button) a second time, such as after reopening the card or by pressing its number key, no longer clears it. With a note written, that used to send the note alone as a comment and leave the action open.

## [1.15.0] - 2026-12-23

Before you upgrade: **this release upgrades the board database**, and v1.14.0 or earlier cannot open it afterwards, so [back up the data directory](https://github.com/argus-foundry/takk/blob/main/RELEASE.md#back-up-before-upgrading-to-v1150) first.

### Added

- Actions have a **Send back** button next to **Done**, for a step you cannot or will not do. It needs a reason (a note, annotation or image). The agent is told the action was not done and why. The card stays on the board as **Sent back**, stops counting as waiting on you, and returns to open and unread when the agent updates it.
- Sent-back actions appear in items as `sent_back`, in counts as `returned` (and not in `open`, `ready` or `deferred`), and in feedback as the result `sent_back`.

### Changed

- "Items left" in Decide, and the "open" count in the Claude Code band, now count only what needs you: todos, tasks, quiet item types and deferred items are left out. Tab and rail counts are unchanged.
- Decide opens on a board with something waiting before one that holds only todos.
- Open actions move to version 2 of the action kind on upgrade, so they get the button too. Their content and revision do not change.
- The database format is newer: v1.14.0 and earlier cannot open it after the upgrade.
- Hosts that map action states, results or counts themselves need to handle `sent_back` and `returned` before they upgrade.

## [1.14.0] - 2026-12-23

### Added

- Item text and Markdown file previews in Decide render much more GitHub-style Markdown: italics, single-tilde strikethrough, backslash escapes, entities, hard line breaks, reference links, autolinks, setext headings, indented code, several paragraphs and blocks inside a list item, footnotes and alert quotes such as `> [!WARNING]`.
- `<br>`, `<kbd>`, `<sub>`, `<sup>` and `<details>` render when written without attributes. All other HTML still shows as text.
- Image syntax shows as a labelled link, and an image with a local path opens in the file viewer. Remote images are never loaded.
- The `board-usage` skill lists what renders and what does not.

### Changed

- As on GitHub, a line of `---` or `===` directly under text now makes it a heading, and text indented four spaces after a blank line is a code block.
- A comment or deletion you had drafted but not sent on newly formatted text may need selecting again after the upgrade.
- Bold and `~~` strikethrough are unchanged. Italics need a space or punctuation around them and no other marker inside, so that code keeps its characters.

### Fixed

- A very long run of text such as `a.a.a.` no longer stalls the search for local paths.

## [1.13.1] - 2026-12-22

### Fixed

- A file path in backticks now opens the file preview, with the same View and Copy path controls as a plain path. This needs local file support, and fenced code blocks stay unlinked.
- One press on the close button closes a short file preview while its "..." menu is open.
- A link followed by a very long run of closing brackets no longer freezes the page.

## [1.13.0] - 2026-12-22

### Added

- Item bodies and Markdown file previews in Decide render tables, fenced code blocks, headings, block quotes, horizontal rules, task-list checkboxes, strikethrough and `*` or `+` bullets. Wide tables scroll inside their own box. Numbered lists keep their first number.

### Changed

- Local file previews in Decide show the content first. The path, size, type, Copy path, Open in new tab and line wrapping are behind a "..." button.
- Image zoom makes the picture as wide as the preview and scrolls up and down. A button beside the file name, or a press on the picture, zooms; neither is offered when the picture already fills the width.

### Fixed

- Zoomed images no longer sit off to one side with a cut-off edge and sideways scrolling.
- Comments and deletion suggestions on item text containing a Markdown link are no longer rejected.

## [1.12.0] - 2026-12-22

### Added

- Decide can preview host-served local files in a modal on desktop and mobile. Embedding hosts supply a same-origin endpoint, and standalone boards offer Copy path by default.

## [1.11.0] - 2026-12-21

### Fixed

- Decide renders Markdown links as clickable labels in item bodies and option summaries, including nested lists and links with query strings.

## [1.10.0] - 2026-12-21

### Added

- The receipt attachment API accepts `?variant=agent` for images up to 2048 pixels on the longest edge and 3.5 MiB. Embedding hosts can fetch these images with the Go client's `GetAgentReplyImage` method.

## [1.9.0] - 2026-12-18

### Added

- Decide has a 🔍 search button in its header, also opened with `/`. Search finds items across every board you can review by item number, such as `#3939`, or by text in the subject, body or note. Results show the item number, board and whether it is open or resolved, and open the item on its board. The REST API adds `GET /api/v1/search?q=`.

## [1.8.0] - 2026-12-17

### Changed

- Decide keeps original pasted and dropped images up to 25 MiB within the canvas limits. Human receipt links serve the originals. MCP returns images up to 2048 pixels on the long edge and 3.5 MiB before base64 encoding.

## [1.7.1] - 2026-12-17

### Fixed

- Pasted screenshots in Decide upload and send in Safari even when the browser cannot save image drafts. Images remain available in the current tab if draft storage fails.

## [1.7.0] - 2026-12-17

### Added

- Paste or drop screenshots into Decide replies. Large images shrink automatically, each draft image has a removable thumbnail, and the agent can view accepted attachments through MCP. [#86](https://github.com/argus-foundry/takk/pull/86)

## [1.6.0] - 2026-12-17

### Added

- Authors can redact an item's previous version with `redact_previous` in `board_update` or REST item PATCH. Decide reviewers can use **Redact previous version** from open cards and closed history. Redaction also clears covered copies in receipts and inbox summaries while preserving response outcomes and written feedback. [#85](https://github.com/argus-foundry/takk/pull/85)

## [1.5.0] - 2026-12-17

### Added

- An edited item now shows what changed. Decide marks an unread edit to an item you had already read **Changed**, shows the author's note, and compares the previous version with the current one: changed fields, added and removed body lines, and added, removed, edited and reordered decision options. **Mark read** clears the badge, and **Previous version** stays available on open cards and in history. Agents can say what changed and why with the new optional `change_note` on `board_update` and `PATCH /items/{item}`, and `GET /items/{item}/change` returns the comparison. [#84](https://github.com/argus-foundry/takk/pull/84)
- An agent can reopen a decision you already answered by editing it with `reopen_answered: true`. It returns to your queue as **Changed after you answered**, with your earlier answer shown as stale until you answer again. Without the flag, a closed decision still cannot be edited. Reopening a decision on an archived board brings the board back. [#84](https://github.com/argus-foundry/takk/pull/84)
- When **Submit** is unavailable, its tooltip says why: nothing is queued, a queued item changed and needs review, a required note is missing, or the session can't respond. [#84](https://github.com/argus-foundry/takk/pull/84)

## [1.4.4] - 2026-12-07

### Changed

- A host that serves Decide on its own origin, such as Argus, can now show it in a frame. Other sites still cannot, and Settings cannot be framed at all. In a frame there is no **Submit & close** (its shortcut submits), the host's return link opens in the whole window and Settings opens in a new tab. [#83](https://github.com/argus-foundry/takk/pull/83)

## [1.4.3] - 2026-12-07

### Fixed

- **Show empty boards** now stays at the bottom of the board sidebar. Before, it floated over a long board list and let board names show through its text. Only the list scrolls, on desktop and in the phone drawer. [#82](https://github.com/argus-foundry/takk/pull/82)

## [1.4.2] - 2026-12-07

### Changed

- Takk now says to run `/reload-plugins` in Claude Code, instead of restarting it or reconnecting from `/mcp`, after a plugin update and when the board tools are missing. [#81](https://github.com/argus-foundry/takk/pull/81)

### Fixed

- `takk update` now ends by naming the release it replaced, the one it installed and whether it restarted the server. It says "is up to date" only when nothing changed. [#81](https://github.com/argus-foundry/takk/pull/81)

## [1.4.1] - 2026-12-07

### Fixed

- On a fresh install, the session you run `/takk:quickstart` in now has the board tools. Before, they never loaded until you reconnected or restarted. To make that work, the plugin now downloads its verified binary when the first session starts, not only during quickstart. [#80](https://github.com/argus-foundry/takk/pull/80)
- `takk mcp` answers a piped request before it exits. Before, it printed nothing. [#80](https://github.com/argus-foundry/takk/pull/80)

## [1.4.0] - 2026-12-07

### Added

- Takk tells you when a newer release is out: a one-line notice on Decide, which you can dismiss, and in the Claude Code band, with the command to run. The server asks GitHub once a day and sends nothing about you. Turn it off with **Check for new releases** in Settings. [#79](https://github.com/argus-foundry/takk/pull/79)
- `takk update` installs the latest release in one step: it verifies the download, restarts the server, and tells you if the Claude Code plugin needs updating too. If anything fails, the version you had keeps running. [#79](https://github.com/argus-foundry/takk/pull/79)

### Changed

- After `claude plugin update takk@takk` and a restart, the binary and a running server update themselves. You no longer need to rerun `/takk:quickstart`, or stop the server. [#79](https://github.com/argus-foundry/takk/pull/79)

## [1.3.0] - 2026-12-07

### Added

- Claude Code agents now get a hint to consider the board when a turn starts without you, either because their last question got no reply or because you have been away for several turns. It is only a hint. Tune it with **Board reminder: turns** and **Board reminder: minutes away** in Settings. [#78](https://github.com/argus-foundry/takk/pull/78)

## [1.2.2] - 2026-12-07

### Added

- A changelog, here and on the product site. [#73](https://github.com/argus-foundry/takk/pull/73)
- A "try the board" demo on the product site, running the real Decide page against sample items in your browser. [#68](https://github.com/argus-foundry/takk/pull/68)

### Changed

- Board data moves to `~/.takk/data`, next to the plugin's binary. The first run of the new CLI moves the old folder (`~/Library/Application Support/takk` on macOS, `~/.config/takk` on Linux) after checking every file and the database, keeps the old folder as a dated backup, updates the login service and restarts the board. Setting `TAKK_DATA_DIR` or `--data-dir` keeps your data where it is. [#76](https://github.com/argus-foundry/takk/pull/76)
- The board tool permission choice is kept in `~/.takk/claude-permissions` instead of the Claude Code folder. An existing choice moves there automatically. [#76](https://github.com/argus-foundry/takk/pull/76)
- `~/.takk/bin/takk uninstall` removes the plugin's CLI, and with `--delete-data` the board data and the whole `~/.takk` folder. Uninstall with `--delete-data` no longer leaves lock files, a `-journal` file or the move's backups behind. [#76](https://github.com/argus-foundry/takk/pull/76)

### Fixed

- During first-run setup, the **try a different theme** card now closes even if you save a new theme the moment the card appears. Before, it could stay open until you marked it done. [#77](https://github.com/argus-foundry/takk/pull/77)
- Cmd+Enter and Ctrl+Enter submit your answers on Decide, including right after you pick an option. Before, the focused card took the key and reopened instead. [#75](https://github.com/argus-foundry/takk/pull/75)

## [1.2.1] - 2026-12-06

### Fixed

- On wide screens, such as tablets and phones in landscape, Decide stays one screen tall, so only the cards scroll and the Submit bar stays pinned. [#71](https://github.com/argus-foundry/takk/pull/71)
- The tab strip has a solid background, so card text no longer shows through it. [#71](https://github.com/argus-foundry/takk/pull/71)

## [1.2.0] - 2026-12-06

### Added

- Ready-built binaries with checksums for each release, for macOS (Apple silicon and Intel) and Linux (x86-64 and ARM64). [#72](https://github.com/argus-foundry/takk/pull/72)

### Changed

- The Claude Code plugin no longer needs Go. Quickstart downloads the binary for the plugin's version, checks it and installs it in `~/.takk/bin`. If it cannot download one, it builds with Go and keeps everything under `~/.takk`. [#72](https://github.com/argus-foundry/takk/pull/72)
- The plugin's version number now matches the Takk release. [#72](https://github.com/argus-foundry/takk/pull/72)

## [1.1.1] - 2026-12-06

### Fixed

- Decision options can have uppercase ids, such as `A` and `B`. [#69](https://github.com/argus-foundry/takk/pull/69)

## [1.1.0] - 2026-12-06

### Added

- A first-run card that invites you to try a different theme. [#66](https://github.com/argus-foundry/takk/pull/66)
- A first-run routing choice, **Allow agents to choose**, which replaces **Named boards only**. [#66](https://github.com/argus-foundry/takk/pull/66)

### Changed

- Clearer wording on the first-run setup cards. Item types are now managed in Settings instead of during setup. [#66](https://github.com/argus-foundry/takk/pull/66)
- "Kinds" are now called "types" in Decide, Settings and the docs. The API and config keys are unchanged. [#66](https://github.com/argus-foundry/takk/pull/66)

### Fixed

- Changing the theme no longer makes the running server report that it is using earlier settings. [#66](https://github.com/argus-foundry/takk/pull/66)

## [1.0.0] - 2026-12-05

From this release the REST API, MCP tools, CLI and Go embedding API follow semantic versioning.

### Added

- A product site. [#63](https://github.com/argus-foundry/takk/pull/63)

### Fixed

- Opening Decide in the Claude desktop app no longer prints a debug line in the chat. [#65](https://github.com/argus-foundry/takk/pull/65)
- Agents' first board posts no longer fail on a blocking action with a trigger, and a rejected post now says which field is wrong. [#65](https://github.com/argus-foundry/takk/pull/65)

## [0.14.15] - 2026-12-05

### Fixed

- The Decide header no longer crowds in windows between 481 and 720 pixels wide. [#64](https://github.com/argus-foundry/takk/pull/64)

## [0.14.14] - 2026-12-05

### Fixed

- The Claude Code status band shows your board within about a second of a session starting, not only after the agent's first post. [#62](https://github.com/argus-foundry/takk/pull/62)

## [0.14.13] - 2026-12-05

### Changed

- The type tabs in Decide float on the page instead of sitting on a dark block. [#61](https://github.com/argus-foundry/takk/pull/61)

## [0.14.12] - 2026-12-05

### Changed

- Agents are told the exact shape of decision options, and simple lists of labels are accepted too. [#60](https://github.com/argus-foundry/takk/pull/60)
- The Claude Code band says when a project is not set up yet. [#60](https://github.com/argus-foundry/takk/pull/60)
- A hidden desktop pane keeps Decide in the pane and tells you how to show it. [#60](https://github.com/argus-foundry/takk/pull/60)

### Removed

- The **Take the recommendations** button and its Shift+R shortcut. [#60](https://github.com/argus-foundry/takk/pull/60)

### Fixed

- Windows about 600 to 900 pixels wide keep the desktop header, tab counts and Submit buttons. [#60](https://github.com/argus-foundry/takk/pull/60)

## [0.14.11] - 2026-12-05

### Fixed

- In a narrow window the tab bar no longer covers the top of the card below it. [#58](https://github.com/argus-foundry/takk/pull/58)

## [0.14.10] - 2026-12-05

### Fixed

- The desktop pane accepts local addresses such as `localhost` and `takk.test`. [#57](https://github.com/argus-foundry/takk/pull/57)

## [0.14.9] - 2026-12-05

### Fixed

- The desktop pane always opens at `localhost`, and says when the installed CLI is older than the plugin. [#56](https://github.com/argus-foundry/takk/pull/56)

## [0.14.8] - 2026-12-05

### Changed

- The **Show empty boards** switch stays at the bottom of the sidebar, and the Queued responses page explains what it holds. [#55](https://github.com/argus-foundry/takk/pull/55)

## [0.14.7] - 2026-12-05

### Fixed

- Decide no longer shows unstyled and signed out in the desktop pane. [#54](https://github.com/argus-foundry/takk/pull/54)

## [0.14.6] - 2026-12-05

### Fixed

- Opening Decide no longer reports success while the desktop pane is hidden. [#53](https://github.com/argus-foundry/takk/pull/53)

## [0.14.5] - 2026-12-05

### Fixed

- The desktop pane finds its new tab and reuses an open Decide tab. [#52](https://github.com/argus-foundry/takk/pull/52)

## [0.14.4] - 2026-12-05

### Fixed

- The desktop pane no longer gives up after missing the tab once, and a repeated click while opening is ignored. [#51](https://github.com/argus-foundry/takk/pull/51)

## [0.14.3] - 2026-12-05

### Fixed

- The status band connects within about a second of the board being ready. [#50](https://github.com/argus-foundry/takk/pull/50)
- The desktop pane finds its tab in more cases. [#50](https://github.com/argus-foundry/takk/pull/50)

## [0.14.2] - 2026-12-05

### Changed

- The status band shows **connecting…** at startup instead of **offline**, and a desktop pane fallback says why. [#49](https://github.com/argus-foundry/takk/pull/49)

## [0.14.1] - 2026-12-05

### Changed

- The status band link now reads **view takk board**. [#48](https://github.com/argus-foundry/takk/pull/48)

### Fixed

- The desktop pane reuses an open Decide tab, and falls back to your browser if the page does not load. [#48](https://github.com/argus-foundry/takk/pull/48)

## [0.14.0] - 2026-12-05

### Changed

- Opening Decide in the Claude desktop app's browser pane is now a setting, off by default, because Claude can operate the board as you there. [#47](https://github.com/argus-foundry/takk/pull/47)

## [0.13.1] - 2026-12-05

### Changed

- Tidier Decide layout: an empty-boards switch, a board menu beside the tabs and a single menu button on narrow screens. [#46](https://github.com/argus-foundry/takk/pull/46)

## [0.13.0] - 2026-12-05

### Added

- Remove (archive) a board from Decide, and restore it later. [#45](https://github.com/argus-foundry/takk/pull/45)

### Changed

- Boards with nothing open fold away. [#45](https://github.com/argus-foundry/takk/pull/45)

### Fixed

- A fresh install no longer shows a dot on boards with nothing waiting. [#45](https://github.com/argus-foundry/takk/pull/45)

## [0.12.3] - 2026-12-05

### Added

- In the Claude desktop app, Decide opens in the built-in browser pane. [#44](https://github.com/argus-foundry/takk/pull/44)

## [0.12.2] - 2026-12-05

### Changed

- Bullets separate the parts of the status band. [#43](https://github.com/argus-foundry/takk/pull/43)

## [0.12.1] - 2026-12-05

### Changed

- The band's **view board** link is plain underlined text, without brackets. [#42](https://github.com/argus-foundry/takk/pull/42)

## [0.12.0] - 2026-12-05

### Added

- `takk open` and `/takk open` start the server if needed and open Decide in one step. The status band gets a clickable link. [#41](https://github.com/argus-foundry/takk/pull/41)

### Changed

- `/takk` on its own now opens Decide. The item snapshot moved to `/takk status`. [#41](https://github.com/argus-foundry/takk/pull/41)

## [0.11.1] - 2026-12-05

### Changed

- The plugin command is `/takk` instead of `/board`, so it no longer collides with other plugins. [#40](https://github.com/argus-foundry/takk/pull/40)

## [0.11.0] - 2026-12-05

### Added

- A board with its own list of item types can go back to the default list through the API. [#39](https://github.com/argus-foundry/takk/pull/39)

## [0.10.3] - 2026-12-05

### Fixed

- Board tools no longer fail with "credential rejected" once the `takk.board` domain is active, and refusals now give the real reason. [#38](https://github.com/argus-foundry/takk/pull/38)

## [0.10.2] - 2026-12-05

### Added

- `TAKK_PLUGIN_DISABLED` turns the plugin off for a session. [#37](https://github.com/argus-foundry/takk/pull/37)

### Changed

- The status band is labelled **takk board**. [#37](https://github.com/argus-foundry/takk/pull/37)

## [0.10.1] - 2026-12-05

### Fixed

- Installing the macOS login service works. [#36](https://github.com/argus-foundry/takk/pull/36)
- Read-only guidance in Settings is legible in every theme. [#35](https://github.com/argus-foundry/takk/pull/35)

## [0.10.0] - 2026-12-05

### Added

- Manage item types in Settings: turn them on or off, add your own and write when agents should use each. Agents receive that guidance when their session starts. [#34](https://github.com/argus-foundry/takk/pull/34)

## [0.9.0] - 2026-12-05

### Added

- Guides for the checkout scripts and for releasing. [#33](https://github.com/argus-foundry/takk/pull/33)

### Changed

- The Tasks tab is now something an embedding app switches on. Takk on its own no longer shows it. [#33](https://github.com/argus-foundry/takk/pull/33)

## [0.8.1] - 2026-12-05

### Fixed

- A display name saved in an embedded Settings page survives a restart of the host app. [#32](https://github.com/argus-foundry/takk/pull/32)

## [0.8.0] - 2026-12-05

### Added

- Apps that embed Takk can show its Settings page. [#30](https://github.com/argus-foundry/takk/pull/30)

## [0.7.0] - 2026-12-04

### Added

- Eight built-in themes plus System, and custom themes that agents can write and install. [#29](https://github.com/argus-foundry/takk/pull/29)

## [0.6.0] - 2026-12-04

### Fixed

- Hiding a board immediately blocks human access to it. [#28](https://github.com/argus-foundry/takk/pull/28)

## [0.5.0] - 2026-12-04

### Added

- API reads for following new events and paging through recently finished items. [#27](https://github.com/argus-foundry/takk/pull/27)

## [0.4.0] - 2026-12-04

### Added

- API support for apps that embed Takk: changing an item's type, updating release evidence, dismissing and closing items, and counts of ready items. [#26](https://github.com/argus-foundry/takk/pull/26)

## [0.3.0] - 2026-12-04

### Added

- Nested boards in the Decide sidebar, a view of tasks and their release evidence, and links straight to an item. [#25](https://github.com/argus-foundry/takk/pull/25)

## [0.2.0] - 2026-12-04

### Added

- API support for coordinating apps: board hierarchy and rosters, counts and events across boards, and importing history. [#24](https://github.com/argus-foundry/takk/pull/24)

## [0.1.0] - 2026-12-04

The first release.

### Added

- A local board service with a SQLite database, a REST API and MCP tools for agents. [#2](https://github.com/argus-foundry/takk/pull/2), [#3](https://github.com/argus-foundry/takk/pull/3), [#4](https://github.com/argus-foundry/takk/pull/4)
- Decide, the page where you answer decisions and work through what agents posted. [#4](https://github.com/argus-foundry/takk/pull/4), [#9](https://github.com/argus-foundry/takk/pull/9)
- A Claude Code plugin with a status band and a wake-up when you answer, and setup for Codex. [#5](https://github.com/argus-foundry/takk/pull/5)
- One-command quickstart with first-run setup on the board itself. [#8](https://github.com/argus-foundry/takk/pull/8), [#11](https://github.com/argus-foundry/takk/pull/11)
- An optional macOS login service and an optional `https://takk.board` address. [#12](https://github.com/argus-foundry/takk/pull/12), [#13](https://github.com/argus-foundry/takk/pull/13)
- A Settings page. [#21](https://github.com/argus-foundry/takk/pull/21)
- A Go package and client for embedding the board in another app. [#22](https://github.com/argus-foundry/takk/pull/22)

[Unreleased]: https://github.com/argus-foundry/takk/compare/v1.17.0...HEAD
[1.17.0]: https://github.com/argus-foundry/takk/compare/v1.16.0...v1.17.0
[1.16.0]: https://github.com/argus-foundry/takk/compare/v1.15.0...v1.16.0
[1.15.0]: https://github.com/argus-foundry/takk/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/argus-foundry/takk/compare/v1.13.1...v1.14.0
[1.13.1]: https://github.com/argus-foundry/takk/compare/v1.13.0...v1.13.1
[1.13.0]: https://github.com/argus-foundry/takk/compare/v1.12.0...v1.13.0
[1.12.0]: https://github.com/argus-foundry/takk/compare/v1.11.0...v1.12.0
[1.11.0]: https://github.com/argus-foundry/takk/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/argus-foundry/takk/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/argus-foundry/takk/compare/v1.8.0...v1.9.0
[1.8.0]: https://github.com/argus-foundry/takk/compare/v1.7.1...v1.8.0
[1.7.1]: https://github.com/argus-foundry/takk/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/argus-foundry/takk/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/argus-foundry/takk/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/argus-foundry/takk/compare/v1.4.4...v1.5.0
[1.4.4]: https://github.com/argus-foundry/takk/compare/v1.4.3...v1.4.4
[1.4.3]: https://github.com/argus-foundry/takk/compare/v1.4.2...v1.4.3
[1.4.2]: https://github.com/argus-foundry/takk/compare/v1.4.1...v1.4.2
[1.4.1]: https://github.com/argus-foundry/takk/compare/v1.4.0...v1.4.1
[1.4.0]: https://github.com/argus-foundry/takk/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/argus-foundry/takk/compare/v1.2.2...v1.3.0
[1.2.2]: https://github.com/argus-foundry/takk/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/argus-foundry/takk/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/argus-foundry/takk/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/argus-foundry/takk/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/argus-foundry/takk/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/argus-foundry/takk/compare/v0.14.15...v1.0.0
[0.14.15]: https://github.com/argus-foundry/takk/compare/v0.14.14...v0.14.15
[0.14.14]: https://github.com/argus-foundry/takk/compare/v0.14.13...v0.14.14
[0.14.13]: https://github.com/argus-foundry/takk/compare/v0.14.12...v0.14.13
[0.14.12]: https://github.com/argus-foundry/takk/compare/v0.14.11...v0.14.12
[0.14.11]: https://github.com/argus-foundry/takk/compare/v0.14.10...v0.14.11
[0.14.10]: https://github.com/argus-foundry/takk/compare/v0.14.9...v0.14.10
[0.14.9]: https://github.com/argus-foundry/takk/compare/v0.14.8...v0.14.9
[0.14.8]: https://github.com/argus-foundry/takk/compare/v0.14.7...v0.14.8
[0.14.7]: https://github.com/argus-foundry/takk/compare/v0.14.6...v0.14.7
[0.14.6]: https://github.com/argus-foundry/takk/compare/v0.14.5...v0.14.6
[0.14.5]: https://github.com/argus-foundry/takk/compare/v0.14.4...v0.14.5
[0.14.4]: https://github.com/argus-foundry/takk/compare/v0.14.3...v0.14.4
[0.14.3]: https://github.com/argus-foundry/takk/compare/v0.14.2...v0.14.3
[0.14.2]: https://github.com/argus-foundry/takk/compare/v0.14.1...v0.14.2
[0.14.1]: https://github.com/argus-foundry/takk/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/argus-foundry/takk/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/argus-foundry/takk/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/argus-foundry/takk/compare/v0.12.3...v0.13.0
[0.12.3]: https://github.com/argus-foundry/takk/compare/v0.12.2...v0.12.3
[0.12.2]: https://github.com/argus-foundry/takk/compare/v0.12.1...v0.12.2
[0.12.1]: https://github.com/argus-foundry/takk/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/argus-foundry/takk/compare/v0.11.1...v0.12.0
[0.11.1]: https://github.com/argus-foundry/takk/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/argus-foundry/takk/compare/v0.10.3...v0.11.0
[0.10.3]: https://github.com/argus-foundry/takk/compare/v0.10.2...v0.10.3
[0.10.2]: https://github.com/argus-foundry/takk/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/argus-foundry/takk/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/argus-foundry/takk/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/argus-foundry/takk/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/argus-foundry/takk/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/argus-foundry/takk/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/argus-foundry/takk/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/argus-foundry/takk/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/argus-foundry/takk/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/argus-foundry/takk/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/argus-foundry/takk/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/argus-foundry/takk/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/argus-foundry/takk/releases/tag/v0.1.0
