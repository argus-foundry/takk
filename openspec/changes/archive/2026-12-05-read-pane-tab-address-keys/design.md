## Decisions

- **Root cause:** `tabsOf` required a string `url`. The server's tab objects use another key for the address, so every tab was dropped and the opener could neither see its new tab nor reuse an open Decide tab.
- **No address:** a tab with an id but no readable address is kept with an empty address. It is never mistaken for Decide, and the one-new-tab rule still finds it.
