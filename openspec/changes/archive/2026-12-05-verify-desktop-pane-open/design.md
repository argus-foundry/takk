## Decisions

- **Verify, never trust:** after opening, poll the tab list and page text about once a second for up to ten tries. Success needs both the ticket gone from the tab URL (Decide's script ran and stripped it) and page text that is not empty or the loading placeholder.
- **Tolerant readers:** the browser server's result shapes are not documented for mods, so `plugin/hooks/pane.ts` reads JSON in text blocks, structured content or plain lines, and answers nothing rather than guessing. Anything unreadable fails verification and falls back.
- **Probe before opening:** `tabs_context` must succeed before `preview_start`, so a server without the tab tools never gets a live ticket.
- **Cleanup:** a failed tab is closed with `tabs_close`, else navigated to `about:blank`. Tab ids are handed back in the type the server gave them.
- **Reveal:** no call to show the pane is known, so the success text carries the shortcut.
- **Held:** switching the pane to the loopback URL waits for a probe that shows which origin loads.
