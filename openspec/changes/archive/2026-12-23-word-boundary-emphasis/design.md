## Context

The server mirrors the page's rendered text to validate annotation anchors, so the rule has to be identical and simple in both.

## Decisions

- Look past neighbouring `*`, `_` and `~` (at most eight, to stay linear). Emphasis starts after a space or opening punctuation and before text, and ends after text and before a space or closing punctuation. Doubled markers also count `/` as punctuation, so `**yes**/**no**` stays bold.
- A shared corpus, `e2e/testdata/emphasis-corpus.json`, is asserted by both the page test and the Go test.
- Alternative rejected: keep adding special cases. Alternative rejected: allow any non-letter as the outer side, which italicised quoted wildcards and paths.

## Risks

- Stray asterisks where 1.13.1 showed bold, in mid-word and before-slash cases. Accepted: showing a marker is better than eating a character.
- A few inputs that any Markdown renderer italicises, such as `*ptr and &ref*`, still do. The skill says to put code in backticks.
