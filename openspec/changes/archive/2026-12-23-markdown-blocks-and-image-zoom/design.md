## Context

Annotation offsets index the rendered text of each field. The page takes it from the DOM and the server recomputes it in Go, so both parsers must agree exactly.

## Decisions

- One line-based parser in `markup.js`, mirrored in `annotations.go`. A test renders generated inputs through both and compares the text.
- Table cells are separated by a tab and rows by a newline in the rendered text. Highlights skip those separators so no element is inserted between cells.
- A table body row must contain a pipe. GitHub also takes a following line without one, which would swallow the prose or path line after a table.
- Cells beyond the header count join the last cell, so no authored text disappears.
- At most 1000 empty cells are added to short rows per text, so a small input cannot grow into millions of cells.
- Link destinations are judged by one pattern in both implementations, because Go and browser URL parsers disagree. Templated or malformed hosts stay literal.
- No Markdown library: the renderer builds DOM nodes with text only, and a library would not give the server the same projection.

## Risks / Trade-offs

- An unsent annotation draft on a body that uses a newly rendered construct no longer matches and is rejected with an explicit error when sent.

## Out of scope

Raw HTML, embedded images, footnotes, italics, setext headings and indented code blocks stay literal.
