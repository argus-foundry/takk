## Context

Item text is written by agents and is often code. The server mirrors the rendered text to validate annotation anchors.

## Decisions

- No delimiter pairing. Bold and `~~` are two markers around text with none of that marker, on one line, matched before addresses and paths are read, as in 1.13.1.
- Italics (`*`, `_`, `~`) need a space, opening bracket or dash before, a letter or digit at both inner edges, no marker or backtick inside, and a space, closing bracket or sentence punctuation after. The same form applies inside a bold span.
- `e2e/testdata/emphasis-corpus.json` records the 1.13.1 output beside the new one, and both the page and Go tests assert it. A generated-input test checks that only the markers of a matched form disappear.
- Alternative rejected: GitHub's pairing rules, with or without special cases.

## Risks

- No bold italic or other nesting beyond italics inside bold.
- Text that has the italic form is italicised even when it is code, such as `int *p, char* q`. The skill says to put code in backticks.
