## Context

Board decision #2391 assigns file access and policy to the embedding host. Decide and host pages can share the local path renderer.

## Decisions

- Expose an origin-relative endpoint through the Decide body dataset. Accept it through `embed.Options.LocalFilesBaseURL` or standalone TOML `local_files.base_url`.
- Configure the vendorable `LocalPaths` module before rendering. Decide supplies its shared Markdown renderer without local path expansion in previews.
- Use one native modal dialog per document. Cancel pending requests on replacement or close and keep the opener for focus restoration.
- Use host metadata to select the preview. Embed HTML in an empty-sandbox frame. The host must authorize both endpoints and isolate active content served at the raw URL, including direct navigation.
