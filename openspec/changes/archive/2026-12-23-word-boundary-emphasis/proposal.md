## Why

Emphasis in Decide was governed by a growing list of special cases for slashes, exponents and wildcards. Each repair ate characters somewhere else, such as the asterisks in `**/test*/fixtures` or `"s3:*"`.

## What changes

- One word-boundary rule replaces the special cases. When in doubt, markers show as written.
- Some bold that rendered in 1.13.1 now shows its asterisks, such as `v**4**` and `**see /tmp/**`.

## Capabilities

### Modified capabilities

- `decide-page`: Inline Markdown formatting states where emphasis starts and ends.

## Impact

`markup.js`, its Go mirror and the `board-usage` skill. No API change.
