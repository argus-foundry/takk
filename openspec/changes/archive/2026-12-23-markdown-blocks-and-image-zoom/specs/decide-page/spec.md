## REMOVED Requirements

### Requirement: Headings in Markdown previews

**Reason**: Headings now render in item bodies too.
**Migration**: Covered by "Markdown blocks in item bodies and previews".

## MODIFIED Requirements

### Requirement: Preview host-served local files

Decide SHALL preserve absolute and home-relative path detection and literal copying. With no local file endpoint, it SHALL render recognized paths as plain text with Copy path. With an endpoint, the path link and View action SHALL open the same accessible modal.

#### Scenario: Standalone path rendering

- **WHEN** a local path appears without an endpoint configuration
- **THEN** it stays plain text with Copy path and no file URL.

#### Scenario: Allowed preview

- **WHEN** the host allows viewing the selected path
- **THEN** the file content comes first, under a single low-emphasis row holding the truncated file name, a zoom button for a zoomable image, a "File details" button shown as "..." and a compact close button.
- **AND** it displays images with fit and zoom, PDF inline, Markdown through the shared renderer with inert relative links, text in scrollable monospace with a wrapping toggle, and HTML in a frame with scripts and same-origin access sandboxed.

#### Scenario: File details menu

- **WHEN** a user activates "File details"
- **THEN** a menu shows the wrapping, selectable full path, size and type when known, Copy path, the raw link in a new tab, and Wrap lines for text.
- **AND** the button reports its expanded state and the menu is closed each time a file opens.
- **AND** activating the button again, pressing elsewhere in the modal including over an image or frame, or moving focus elsewhere closes it.
- **AND** Escape closes the menu and returns focus to the button, and a second Escape closes the modal.

#### Scenario: Preview unavailable

- **WHEN** a file is unsupported or too large to preview
- **THEN** the modal shows the name, size, an Open / download link and Copy path without opening the menu.
- **WHEN** access is denied or the file cannot be opened
- **THEN** the modal shows the reason and Copy path without opening the menu.

#### Scenario: Modal interaction

- **WHEN** a user views a file at desktop or phone width
- **THEN** the preview fits the viewport, touch targets are at least 44 CSS pixels and keyboard focus stays within the modal.
- **AND** Escape with the menu closed and backdrop click close it and focus returns to the opener.
- **AND** opening another path replaces the current preview.

## ADDED Requirements

### Requirement: Image zoom in file previews

An image preview SHALL open fitted whole. When the fitted image is narrower than the content area, the viewer SHALL offer zoom through the image itself and a keyboard-reachable control with an accessible name. Zoomed, the image SHALL be exactly as wide as the content area, keep its aspect ratio and need only vertical scrolling. The viewer SHALL recompute this when its size changes and SHALL leave browser pinch zoom available.

#### Scenario: Zoom a tall narrow image

- **WHEN** a user zooms a tall narrow image from the control
- **THEN** it fills the content width from its top with no sideways scrolling, and zooming out restores the whole-image fit.

#### Scenario: Zoom from a point on the image

- **WHEN** a user clicks a point on the fitted image
- **THEN** the zoomed view keeps that point in view.

#### Scenario: Image already fills the width

- **WHEN** the fitted image already spans the content width
- **THEN** no zoom control is offered and clicking the image does nothing.

### Requirement: Markdown blocks in item bodies and previews

The shared renderer SHALL render, in item bodies and Markdown file previews: pipe tables, fenced code blocks, `#` headings, block quotes, horizontal rules, `-`, `*`, `+` and numbered lists with display-only task checkboxes, and `~~strikethrough~~`. A block SHALL NOT need blank lines around it. Raw HTML and embedded images SHALL stay literal, and existing escaping and link scheme rules SHALL apply inside every block.

A table SHALL require a header row and a delimiter row with the same number of cells. It SHALL support column alignment, optional outer pipes, `\|`, pipes inside inline code, short rows and long rows without losing text. A following line without a pipe SHALL NOT join the table. A wide table SHALL scroll inside its own container without scrolling the page or modal sideways.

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

- **WHEN** a body or file contains `## Part`, `#123 is an item` and a fenced block containing `# comment`
- **THEN** one heading appears without its markers, and `#123 is an item` and `# comment` stay literal.
