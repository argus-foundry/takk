## Decisions

- **Registry setting:** `setup.desktop_pane` is a boolean in the shared settings registry, so Settings, the API schema, validation, persistence and onboarding all come from one definition. It sits in the Connection group and is not in the embedded key list, so an embedding host's Settings page neither shows nor accepts it.
- **Human-only writes:** the registry is written only through `PATCH /api/v1/settings`, which already requires an owner browser session plus origin and CSRF checks. The change adds no MCP tool or other write route. A test sends the write with agent, administrator and human bearer tokens and expects refusal.
- **Plugin read path:** the plugin runs `open --print --pane`. The CLI loads `config.toml` for the data directory and refuses before starting the server or minting a link unless the setting is on and `--print` is given. One command both reads the setting and returns the link, so the plugin has no separate read to get wrong, and any failure means off.
- **Onboarding:** a `pane` step follows `wake`. The safe choice ("Open in my own browser") is the recommended one.
- **Residual risk:** an agent with write access to the data directory's `config.toml` could edit the file. That is outside the HTTP and MCP surfaces this change closes, and the same access already lets it read the local reviewer credential.
