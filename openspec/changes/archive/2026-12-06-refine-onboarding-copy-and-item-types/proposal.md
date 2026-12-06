## Why

Aaron reviewed every first-run card's wording. Several options were unclear or misleading: "Per project" and "Named boards only" did not say what they do for an agent, the wake option hid that the agent stays idle, the desktop pane card carried a warning that belongs in Settings, and the item kinds card asked for a comma-separated list when Settings already manages types properly. "Kind" is also developer vocabulary for what a person sees as the type of an item.

## What changes

- Reworded address, routing, override, wake and desktop pane cards, as reviewed.
- **Allow agents to choose** replaces the first-run "Named boards only" option. It saves Per repo with board overrides on and skips the override card. Named boards stay in Settings.
- The kinds card leaves onboarding. Custom types are added in Settings.
- A new action card after the first post asks the person to try a different theme and closes when the saved theme changes, or when they mark it done. The completion FYI and auto-archive follow it.
- "Kinds" become "types" wherever a person reads the word: Decide, Settings (**Item types**), the docs, README and site. The wire contract keeps `kind`: MCP fields, REST, the `kinds` config key and `namespace/name`.
- Fix: the server-settings digest ignores the theme, which Settings applies live, so a saved theme no longer makes `takk quickstart` or `takk open` report earlier settings.
- Release notes for v1.1.0.

## Impact

No wire change, so 1.0 consumers are unaffected. A 1.0 board that was waiting on the kinds card when it upgraded moves on to the wake card without applying that answer.
