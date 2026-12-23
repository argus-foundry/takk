## MODIFIED Requirements

### Requirement: Markdown blocks in item bodies and previews

The shared renderer SHALL render, in item bodies and Markdown file previews: pipe tables, fenced code blocks with backticks or tildes, four-space indented code, `#` and setext headings, nested block quotes, horizontal rules, `-`, `*`, `+` and numbered (`1.` or `1)`) lists with display-only task checkboxes, footnotes, and GitHub alert quotes (`[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`). A list item SHALL hold several paragraphs, nested lists of either type and other blocks indented under it. A block SHALL NOT need blank lines around it, except that indented code SHALL NOT interrupt a paragraph. Raw HTML other than the inert tags and embedded images SHALL NOT become live markup, and existing escaping and link scheme rules SHALL apply inside every block. Markdown file previews SHALL show leading front matter as a code block.

A table SHALL require a header row and a delimiter row with the same number of cells. It SHALL support column alignment, inline formatting in cells, optional outer pipes, `\|`, pipes inside inline code, short rows and long rows without losing text. A following line without a pipe SHALL NOT join the table. A wide table SHALL scroll inside its own container without scrolling the page or modal sideways.

#### Scenario: Table between lines of prose

- **WHEN** a body holds a table with prose directly before it and a local path line directly after it
- **THEN** the table has header cells, the prose stays outside it and the path keeps its Copy path and View actions.

#### Scenario: Oversized table

- **WHEN** many short rows follow a very wide header
- **THEN** no more than 1000 empty cells are added.

#### Scenario: Unusual link destination

- **WHEN** a link destination has a templated or malformed host
- **THEN** the page and the server both treat the whole expression as text.

#### Scenario: Pipes in ordinary text

- **WHEN** lines contain pipes without a valid delimiter row
- **THEN** they stay text.

#### Scenario: Annotate in and around a table

- **WHEN** a reviewer selects text in a table cell, or from the prose before it into it, and sends a comment or deletion suggestion
- **THEN** the server accepts the anchor and the table layout is unchanged by the highlight.

#### Scenario: Headings and code

- **WHEN** a body or file contains `## Part`, a line underlined with `===`, `#123 is an item` and a fenced block containing `# comment`
- **THEN** two headings appear without their markers, and `#123 is an item` and `# comment` stay literal.

#### Scenario: Blocks inside a list item

- **WHEN** a list item is followed by an indented second paragraph, a fenced block and a nested numbered list
- **THEN** all of them belong to that item.

#### Scenario: Alert and footnote

- **WHEN** a body holds a `> [!WARNING]` quote and a `[^1]` reference with its definition
- **THEN** a titled warning callout appears without the marker, and the reference shows a number matching a note at the end.

## ADDED Requirements

### Requirement: Inline Markdown formatting

Formatted item text and Markdown file previews SHALL render italics with `*` or `_`, bold with `**` or `__`, both together and nested, strikethrough with `~` or `~~`, code spans delimited by equal runs of backticks, backslash escapes of ASCII punctuation, numeric and common named entities, and hard line breaks from two trailing spaces or a trailing backslash. Emphasis SHALL span wrapped lines of one paragraph.

Identifiers, file names, globs, local paths, web addresses and arithmetic such as `2*3*4` SHALL NOT become emphasis or strikethrough. A lone lowercase word between double underscores, such as `__init__`, SHALL stay literal.

#### Scenario: Nested emphasis

- **WHEN** a body contains `*a **b** c*`, `***both***` and `~once~`
- **THEN** each shows its formatting without markers.

#### Scenario: Code-like text

- **WHEN** a body contains `snake_case_name`, `__init__.py`, `*.go and *.ts`, `src/**/*.ts`, `2*3*4`, `~/a and ~/b` and a web address containing `_` and `*`
- **THEN** every character stays and nothing is italic, bold or struck.

### Requirement: Inert HTML tags

`<br>`, `<kbd>`, `<sub>`, `<sup>` and `<details>` with `<summary>`, written without attributes, SHALL render as elements created without any source attribute. Every other tag, and these tags with attributes or without a matching close, SHALL display as text. An opened details block SHALL stay open while the page refreshes.

#### Scenario: Tag with an attribute

- **WHEN** a body contains `<kbd onclick=x>a</kbd>` or `<img src=x>`
- **THEN** it displays literally and no element is created from it.

#### Scenario: Collapsed details

- **WHEN** a body holds a `<details>` block with a summary
- **THEN** it renders collapsed and opens on the summary without choosing an option.

### Requirement: Image syntax never loads remote content

`![alt](destination)` SHALL NOT create an image element. An HTTP or HTTPS destination SHALL show as a link labelled as an image. A local path SHALL show its label with a Copy path action and, with a local file endpoint, open the file viewer. Any other destination SHALL stay literal.

#### Scenario: Remote image

- **WHEN** a body contains `![chart](https://example.test/c.png)`
- **THEN** a link labelled as an image appears and no request is made until it is followed.

#### Scenario: Local image

- **WHEN** a body contains `![shot](/tmp/shot.png)` and an endpoint is configured
- **THEN** activating the labelled control previews the file.

### Requirement: Reference links and autolinks

Reference links (`[text][ref]`, `[ref][]`, `[ref]`), `<address>` autolinks, bare `www.` addresses and bare email addresses SHALL link under the same scheme rules as inline links. An inline or reference link MAY carry a quoted title. A definition SHALL be hidden only when its destination is allowed and something references it; otherwise its line SHALL stay visible.

#### Scenario: Reference link

- **WHEN** a body uses `[the report][r]` and defines `[r]: https://example.test/r`
- **THEN** one link labelled `the report` appears and the definition line is hidden.

#### Scenario: Line that only looks like a definition

- **WHEN** a body contains `[error]: timeout`
- **THEN** the line stays visible.

### Requirement: Formatted text keeps annotations and stays responsive

Rendered text, including all formatting above, SHALL match the server projection used for annotation anchors. Rendering long runs of delimiters or brackets and deeply nested input SHALL take time proportional to its length within fixed nesting limits.

#### Scenario: Annotate formatted text

- **WHEN** a reviewer selects across italics, a list item paragraph, a footnote reference or an alert and submits a comment
- **THEN** the server accepts the anchor.

#### Scenario: Hostile input

- **WHEN** a body holds a very long run of `*`, `_`, `[`, `>`, backticks or nested markers
- **THEN** it renders without stalling.
