## Why

Agents write ordinary GitHub-flavored Markdown in item bodies, but Decide renders only part of it. Italics, reference links, autolinks, nested block content, footnotes and alerts show as source text, and agents have no list of what works.

## What Changes

- Render the rest of the GitHub-flavored Markdown that makes sense in item text and Markdown file previews: emphasis in every nesting, single and double strikethrough, multi-backtick code, escapes, entities, hard breaks, reference links, autolinks, image links, setext headings, indented code, block content inside list items, footnotes and alerts.
- Allow five inert HTML tags (`<br>`, `<kbd>`, `<sub>`, `<sup>`, `<details>` with `<summary>`), only without attributes. All other HTML stays text.
- Keep the server's rendered-text projection identical to the page so annotations keep anchoring.
- Tell agents in the `board-usage` skill what renders and what does not.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `decide-page`: wider Markdown support in item text and file previews.

## Impact

`internal/api/static/markup.js`, `internal/board`, Decide styles, the site demo copy and the `board-usage` skill. No API, storage or dependency change. Some existing item text renders differently, as it would on GitHub: a line of `---` or `===` under prose makes a heading, and four-space indented text becomes a code block.
