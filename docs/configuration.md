# Configuration

Themes and the REST API. Server settings live in [Settings](settings.md).

## Make your own theme


In Claude Code, use `/takk:theme-authoring` or open **Make your own with your agent** in Settings and copy the prompt. Describe the look you want. The agent can validate its design, install it, and set it as the active theme if you ask. Find the installed style alongside the built-ins in Settings.

You can also create a `themes/reading-room.toml` file in the data directory. Use a lowercase filename with letters, digits, or hyphens. Keep the filename to preserve the selection when changing the display name.

```toml
name = "Reading room"
extends = "bookish"

[tokens]
surface = "#fff8eb"
ink = "#38261c"
accent = "#754326"
body = "serif"
card-space = "24px 30px"
```

The theme inherits every token you omit. Reload Settings or the board after changing the file. Settings shows validation errors and contrast warnings. Use the `theme_schema` MCP tool for the complete token reference and safe font stacks.


## Local file previews

Decide offers **Copy path** by default. To enable previews, an embedding host sets `embed.Options.LocalFilesBaseURL` to an origin-relative path such as `/api/local-files`. A reverse proxy serving the standalone binary can configure the same capability in `config.toml`.

```toml
[local_files]
base_url = "/api/local-files"
```

The host serves both routes on the same origin as Decide. The browser sends the original absolute or home-relative path as a URL-encoded `path` query parameter and includes session credentials. Scope the host session cookie to cover both routes. Decide's own review cookie is scoped to `/api/v1/`.

| Request | Response |
| --- | --- |
| `GET {base_url}/meta?path=…` | JSON with `allowed`, `path`, `name`, `size` in bytes, `media_type`, `kind` and `reason`. Supported kinds are `image`, `pdf`, `markdown`, `text`, `html` and `other`. Set `too_large: true` to show a download link for an allowed file above the preview limit. |
| `GET {base_url}/raw?path=…` | Bytes with the correct `Content-Type`. |

Return a JSON `reason` for 401, 403, 404 and 413. Use 413 for a file that exceeds preview limits and include the name and size when available. The host authorizes each request independently and controls which paths can be served. Use `X-Content-Type-Options: nosniff` and enforce an empty `Content-Security-Policy: sandbox` on raw HTML responses so opening the raw URL directly also isolates it. Serve other active file types as attachments. Embedded HTML and PDF require the host's framing policy to permit the preview.

Host pages can load `local-paths.js` and `local-paths.css` directly. Configure the module before rendering and append text into a DOM element. `BoardLocalPaths` is an alias for the same API.

```js
LocalPaths.configure({baseURL: "/api/local-files"});
LocalPaths.append(element, item.body);
```

Pass `renderMarkdown(text, document)` as an optional configuration callback that returns a safely rendered DOM node and leaves relative links inert. Decide supplies its shared renderer, with headings and fenced code enabled. With the two local-path assets alone, Markdown previews use the plain text viewer. Host pages with a CSP must permit same-origin requests and frames and blob images for image previews.

Custom renderers can iterate over `LocalPaths.scan(text)` for `{path, start, end}` matches with end-exclusive JavaScript string offsets. Call `LocalPaths.open(path, opener)` to activate a match. The optional opener receives focus after the dialog closes and defaults to the currently focused element.

## API reference


See the [REST v1 contract](../internal/api/README.md) for board setup, posting,
response batches, and replay.
