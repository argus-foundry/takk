## MODIFIED Requirements

### Requirement: Inline Markdown formatting

Formatted item text and Markdown file previews SHALL render italics with `*` or `_`, bold with `**` or `__`, both together and nested, strikethrough with `~` or `~~`, code spans delimited by equal runs of backticks, backslash escapes of ASCII punctuation, numeric and common named entities, and hard line breaks from two trailing spaces or a trailing backslash. Emphasis SHALL span wrapped lines of one paragraph.

Looking past neighbouring `*`, `_` and `~`, emphasis and strikethrough SHALL start only after the start of text, a space or opening punctuation and before text, and SHALL end only after text and before the end of text, a space or closing punctuation. Doubled markers SHALL also count `/` as punctuation. Markers that do not meet this SHALL display as written.

Identifiers, file names, globs, local paths, web addresses and arithmetic such as `2*3*4` SHALL NOT become emphasis or strikethrough. A lone lowercase word between double underscores, such as `__init__`, SHALL stay literal.

#### Scenario: Nested emphasis

- **WHEN** a body contains `*a **b** c*`, `***both***` and `~once~`
- **THEN** each shows its formatting without markers.

#### Scenario: Code-like text

- **WHEN** a body contains `snake_case_name`, `__init__.py`, `*.go and *.ts`, `src/**/*.ts`, `2*3*4`, `~/a and ~/b` and a web address containing `_` and `*`
- **THEN** every character stays and nothing is italic, bold or struck.

#### Scenario: Bold either side of a slash

- **WHEN** a body contains `**Yes**/**no**`
- **THEN** both words are bold without markers.

#### Scenario: Marker inside a word

- **WHEN** a body contains `v**4**`, `**see /tmp/**` or `**/test*/fixtures`
- **THEN** every character stays and nothing is bold or italic.
