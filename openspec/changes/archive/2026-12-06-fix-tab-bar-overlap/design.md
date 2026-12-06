## Decisions

- **Cause:** `.toolbar` is `position: sticky; top: var(--bar-h)`. Below 850px it becomes `position: relative`, and a relative offset moves the box without moving its layout space, so the bar was drawn 52px low and covered the next element.
- **Fix:** reset `top` where the position is overridden. The phone layout, which sets its own sticky `top: 0`, is unaffected.
