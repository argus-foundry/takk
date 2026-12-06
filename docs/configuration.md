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


## API reference


See the [REST v1 contract](../internal/api/README.md) for board setup, posting,
response batches, and replay.
