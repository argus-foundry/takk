## ADDED Requirements

### Requirement: Open Decide from the CLI

The CLI SHALL provide `open`, also reachable as `./open.sh` in a checkout, that starts or reuses the local server for the data directory through the same path as quickstart, mints a fresh one-use review link for the current project's board and opens it in the default browser. It SHALL NOT leave a second server running. `--print` SHALL print only the link and not open a browser. `--board` SHALL focus a board by id or exact name among the boards the local reviewer can read and SHALL fail without opening anything for an unknown or ambiguous board. `--data-dir` SHALL select the data directory. On macOS it SHALL focus and navigate an open Decide tab for the same address in Safari or a Chromium-family default browser when scripting allows, and otherwise open a new tab. On Linux it SHALL use `xdg-open`. When no browser can be opened it SHALL print the link and the 90-second note.

#### Scenario: The server is not running

- **WHEN** the operator runs `open --print` and no server is running for the data directory
- **THEN** the server starts and one valid one-use link for the project's board is printed.

#### Scenario: The link is used twice

- **WHEN** a link printed by `open --print` has been exchanged once
- **THEN** a second exchange is refused and a new `open --print` prints a different link.

#### Scenario: Tab reuse is denied or unavailable

- **WHEN** browser scripting is denied or the default browser is unsupported
- **THEN** `open` opens the link in a new tab without an error.

#### Scenario: Unknown board

- **WHEN** `--board` names no readable board
- **THEN** `open` exits with an error naming the board and opens nothing.
