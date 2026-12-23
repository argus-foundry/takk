## Context

The viewer is a modal dialog in `local-paths.js`, vendored by hosts that may supply their own `renderMarkdown` returning any node, including a frame. The literal `#` comes from `BoardDecisions.markup`, which parses only lists and paragraphs.

## Goals / Non-Goals

**Goals:** content-first layout, keyboard and touch access, headings in previews, unchanged `LocalPaths` API.

**Non-Goals:** other Markdown syntax in board text; any change to endpoints, sandboxing or escaping.

## Decisions

- **Headings are opt-in** (`markup(text, doc, localPaths, {blocks: true})`). Annotation anchors hash rendered body text, mirrored in Go. Enabling headings for item bodies would need that mirror changed and would invalidate saved draft offsets.
- **Fences parse with the same option**, so a `#` comment in a code block does not become a heading.
- **A disclosure, not an ARIA menu.** It holds a path, facts and controls, so it uses Tab order and `aria-expanded`.
- **The menu shares a grid cell with the content.** The dialog grows to fit it, so a short preview cannot clip it.
- **A transparent layer under the open menu** catches presses over images and frames, whose events do not reach the dialog.
- **Wrap lines and zoom move into the menu** to keep one row of chrome. Clicking an image still toggles zoom in both directions.

## Risks / Trade-offs

- Wrap lines and zoom take one more press → image click still zooms directly.
