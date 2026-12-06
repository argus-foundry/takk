## Decisions

- **Visibility:** read from the sentence the tab list ends with; unknown wording is treated as unknown (success message kept) and logged so the wording can be matched.
- **Assets:** Decide's page references same-origin `/decide/*.css` and `.js` only, and sets `script-src 'self'; style-src 'self'`. No code cause is visible, so the report asks the browser itself. Tool names `read_network_requests` and `read_console_messages` are assumed; a failure to read them is ignored.
