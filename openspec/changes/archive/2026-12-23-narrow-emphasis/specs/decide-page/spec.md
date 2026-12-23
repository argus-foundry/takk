## MODIFIED Requirements

### Requirement: Inline Markdown formatting

Formatted item text and Markdown file previews SHALL render bold with `**` and strikethrough with `~~` around text on one line that contains none of that marker. They SHALL render italics with `*` or `_`, and strikethrough with a single `~`, only where the marker pair follows the start of the text, a space, an opening bracket or a dash; starts and ends with a letter or digit; holds no `*`, `_`, `~` or backtick; and is followed by the end of the text, a space, a closing bracket or sentence punctuation. The italic form SHALL also apply inside bold and strikethrough. Markers that meet neither form, including `__`, SHALL display as written.

Formatted text SHALL also render code spans delimited by equal runs of backticks, backslash escapes of ASCII punctuation, numeric and common named entities, and hard line breaks from two trailing spaces or a trailing backslash. A lone `_` or `*` inside an identifier, glob, path or address SHALL NOT become emphasis.

#### Scenario: Nested emphasis

- **WHEN** a body contains `**bold with _italic_ inside**` and `~once~`
- **THEN** each shows its formatting without markers.

#### Scenario: Code-like text

- **WHEN** a body contains `count(*)`, `__DEV__`, `snake_case_name`, `*.go and *.ts`, `src/**/*.ts`, `2*3*4` and `~/a and ~/b`
- **THEN** every character stays and nothing is italic, bold or struck.

#### Scenario: Marker inside bold

- **WHEN** a body contains `**Use count(*)** here`
- **THEN** it reads as written, as it did in 1.13.1.
