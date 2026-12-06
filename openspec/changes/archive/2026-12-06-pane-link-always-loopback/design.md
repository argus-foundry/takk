## Decisions

- **Check in the plugin, not just the CLI:** the plugin is updated separately from the binary, so an old binary can hand it a domain link. Refusing at the plugin turns a silent blocked page into a clear reason.
- **TLS:** the loopback name is reached over https when the server has a certificate; the server already accepts `https://localhost` hosts.
