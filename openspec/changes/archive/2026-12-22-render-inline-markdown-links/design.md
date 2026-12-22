## Context

Decide renders item bodies and option text through one browser formatter. Its inline stage recognizes bold and code, then detects bare URLs in remaining text.

## Goals

- Preserve the destination, including query strings and balanced parentheses.
- Render the label and destination safely and keep bare links and code spans working.

## Decisions

- Consume a complete Markdown link in the inline formatter before passing other text to the bare-URL matcher. Emit links through DOM text and attribute APIs after validating the destination's scheme.
- Exercise the shared formatter in unit tests and verify the actual card and search-to-card flow through the browser harness.

## Risks and tradeoffs

The lightweight formatter supports labeled inline links with balanced parentheses in the destination. Code spans and item comparison text retain their literal display.
