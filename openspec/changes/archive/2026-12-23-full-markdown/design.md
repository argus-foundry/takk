## Context

`markup.js` builds DOM nodes from item text. `boardRenderedText` in Go rebuilds the same text to validate annotation anchors, and a differential test compares them on random input.

## Decisions

- **Hand-written parser on both sides, no library.** A Markdown library would differ between JavaScript and Go, and the page has no build step. Both sides parse code points with the same steps, so indices and limits agree.
- **Block tree, then inline.** Reference and footnote definitions apply to the whole text, so blocks are parsed first.
- **Guards where agent text differs from prose.** URLs and local paths are consumed before delimiters are read. A lone `*` or `~` between letters or digits, and delimiters touching `/` or a file suffix, stay literal, so globs and `2*3*4` survive. This is stricter than GitHub.
- **Nothing is silently dropped.** A definition is hidden only when it is a safe link that something references; a footnote definition is moved to the end even when unused.
- **Bounded work.** Bracket, parenthesis, code and tag pairs are found once per text; delimiter matching remembers failed searches; nesting and destination length are capped.
- **Alert titles are style, not text**, so they never enter annotation offsets.

## Risks

An unsent browser draft anchored on the old rendering of affected text is rejected with a per-annotation error after upgrade and has to be re-selected. Accepted: drafts are short-lived and nothing is sent wrongly.

## Left out

Math, Mermaid and syntax highlighting need libraries. Emoji shortcodes need a large table and Unicode emoji already work. `==highlight==`, `^super^` and definition lists are not GitHub Markdown and collide with code-like text. `#123`, `@name` and commit autolinks have no target here. Lazy block quote continuation would pull following prose into quotes in existing items. HTML comments and other tags stay visible text. Named entities are limited to a common list.
