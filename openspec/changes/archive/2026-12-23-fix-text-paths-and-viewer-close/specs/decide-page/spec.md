## ADDED Requirements

### Requirement: Local paths in inline code

With a local file endpoint, an inline code span whose whole content is one local path, as recognized in ordinary text, SHALL offer that path's link, View and Copy path controls inside the code span. A path containing spaces SHALL need the same quotes as in ordinary text. Any other code span, every fenced code block, and every code span when no endpoint is configured SHALL stay literal. The rendered text SHALL NOT change.

#### Scenario: Path in backticks

- **WHEN** a body contains a code span holding `~/.sketch/staging/x/report.html`, an absolute path or a quoted path with spaces
- **THEN** the path opens the file viewer and the code span's text is unchanged.

#### Scenario: Code that is more than a path

- **WHEN** a code span holds a command, two paths, a path with trailing punctuation or a web address
- **THEN** it stays literal.

#### Scenario: No endpoint

- **WHEN** no local file endpoint is configured
- **THEN** a code span holding a path stays literal.

### Requirement: One press closes the file viewer

One press on the file viewer's close button SHALL close the viewer, including while the "File details" menu is open, without the button moving first.

#### Scenario: Close a short preview with the menu open

- **WHEN** a user presses close on a short preview whose open menu has made the dialog taller
- **THEN** the viewer closes on that press.

### Requirement: Long bare links stay responsive

Trimming sentence punctuation and unbalanced closing brackets from a bare link SHALL take time proportional to its length. Balanced brackets SHALL stay in the link.

#### Scenario: Very long run of closing brackets

- **WHEN** a bare link is followed by hundreds of thousands of `)`
- **THEN** the body renders without stalling, the link ends before the run and no text is lost.
