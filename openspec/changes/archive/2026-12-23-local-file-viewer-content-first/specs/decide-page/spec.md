## MODIFIED Requirements

### Requirement: Preview host-served local files

Decide SHALL preserve absolute and home-relative path detection and literal copying. With no local file endpoint, it SHALL render recognized paths as plain text with Copy path. With an endpoint, the path link and View action SHALL open the same accessible modal.

#### Scenario: Standalone path rendering

- **WHEN** a local path appears without an endpoint configuration
- **THEN** it stays plain text with Copy path and no file URL.

#### Scenario: Allowed preview

- **WHEN** the host allows viewing the selected path
- **THEN** the file content comes first, under a single low-emphasis row holding the truncated file name, a "File details" button shown as "..." and a compact close button.
- **AND** it displays images with fit, zoom and pan, PDF inline, Markdown through the shared renderer with inert relative links, text in scrollable monospace with a wrapping toggle, and HTML in a frame with scripts and same-origin access sandboxed.

#### Scenario: File details menu

- **WHEN** a user activates "File details"
- **THEN** a menu shows the wrapping, selectable full path, size and type when known, Copy path, the raw link in a new tab, and Wrap lines for text or zoom for images.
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

### Requirement: Headings in Markdown previews

The shared renderer SHALL render lines starting with one to six `#` characters and a space as headings in Markdown file previews. A `#` inside code, or not followed by a space such as `#123`, SHALL stay literal. Fenced code blocks SHALL display their lines literally. Board item text and its annotation anchors SHALL be unaffected.

#### Scenario: Preview a document with headings

- **WHEN** a Markdown file contains `# File viewer test`, `## Part`, `#123 is an item` and a fenced block containing `# comment`
- **THEN** the preview shows two headings without their markers, and shows `#123 is an item` and `# comment` literally.
