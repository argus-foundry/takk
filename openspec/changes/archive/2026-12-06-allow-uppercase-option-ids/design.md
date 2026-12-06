## Decisions

- Widen the id pattern to `[A-Za-z0-9][A-Za-z0-9-]{0,39}` and match ids exactly. Lowercasing on post was rejected: the agent would then receive an answer naming an id it never sent.
- Reserve `other` case-insensitively, so `Other` cannot sit beside the free-form `other` answer.
- Ids made from labels stay lowercase.
