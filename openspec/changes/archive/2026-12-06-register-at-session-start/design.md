## Decisions

- Registration runs in a background retry loop started with the proxy and also at initialize (so a first session sees the daemon instructions). The credential file is registered under the existing cross-process lock and reused, so concurrent attempts yield one credential.
- The band keeps "not set up for this project yet" for a project that still has no credential, which now means registration was impossible, such as no running server.
- Measured on a running server: the credential file exists 0.08s after the session starts; the band, which polls once a second, shows the board within about 1s. Before, it appeared only after the first tool call.
