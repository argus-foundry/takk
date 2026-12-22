## ADDED Requirements

### Requirement: Host-configured local file capability

The service SHALL accept the same-origin local file base URL through `embed.Options.LocalFilesBaseURL` for hosts and `local_files.base_url` in standalone TOML. The browser module SHALL accept `LocalPaths.configure({baseURL})` for host pages and perform no filesystem reads. Hosts SHALL be able to scan text for path ranges and open the viewer directly when rendering their own links.

#### Scenario: Same-origin file requests

- **WHEN** a viewer opens a local path with the capability configured
- **THEN** it sends a credentialed GET to `{baseURL}/meta?path=<encoded path>` before requesting any raw data via `{baseURL}/raw?path=<encoded path>`.
- **AND** it uses the host's `allowed`, `path`, `name`, `size`, `media_type`, `kind`, optional `too_large`, and `reason` fields to present previews or errors, including a JSON reason from status 401, 403, 404 or 413.
