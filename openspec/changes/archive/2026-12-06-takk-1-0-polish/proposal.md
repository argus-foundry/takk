## Why

Last fixes before Takk 1.0. Opening Decide in the desktop pane printed a debug line into the chat each time, and an agent's first demo posts failed twice for a new user (a blocking action carrying a trigger was rejected with a bare `invalid board operation`, and a decision's JSON held an unescaped inner quote).

## What changes

- A successful pane open says nothing; pane diagnostics go to the debug log. A hidden pane or a failed open still gives one plain sentence.
- A blocking action with a trigger posts. Every post or update rejection names the field and the expected shape.
- The instructions, tool description and skill warn against double quotes inside string values and explain action fields.
- Release notes, the 1.x versioning rules and the plugin version for v1.0.0.
