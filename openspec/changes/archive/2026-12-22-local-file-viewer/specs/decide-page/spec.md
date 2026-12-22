## ADDED Requirements

### Requirement: Preview host-served local files

Decide SHALL preserve absolute and home-relative path detection and literal copying. With no local file endpoint, it SHALL render recognized paths as plain text with Copy path. With an endpoint, the path link and View action SHALL open the same accessible modal.

#### Scenario: Standalone path rendering

- **WHEN** a local path appears without an endpoint configuration
- **THEN** it stays plain text with Copy path and no file URL.

#### Scenario: Allowed preview

- **WHEN** the host allows viewing the selected path
- **THEN** the modal shows the name, full path, copy control, raw link in a new tab and close control.
- **AND** it displays images with fit, zoom and pan, PDF inline, Markdown through the shared renderer with inert relative links, text in scrollable monospace with a wrapping toggle, and HTML in a frame with scripts and same-origin access sandboxed.

#### Scenario: Preview unavailable

- **WHEN** a file is unsupported or too large to preview
- **THEN** the modal shows the file information and an Open / download link.
- **WHEN** access is denied
- **THEN** the modal shows the host's reason and provides Copy path.

#### Scenario: Modal interaction

- **WHEN** a user views a file at desktop or phone width
- **THEN** the preview fits the viewport and keyboard focus stays within the modal.
- **AND** Escape and backdrop click close it and focus returns to the opener.
- **AND** opening another path replaces the current preview.
