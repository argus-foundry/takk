## Context

First-run cards come from one registry in `internal/config/settings.go` (card metadata beside each setting) and a step machine in `internal/board/onboarding.go`. The board service already supports the two things "Allow agents to choose" needs: a default ownership mode (`project`, `session`, `named`) that names the board an agent gets when it does not pick one, and `allow_override`, which lets an agent create or select another board.

## Decisions

### D1. "Allow agents to choose" is Per repo plus overrides on

The option is not a new board mode. Picking it saves `board.mode = "project"` and `board.allow_override = true`. An agent that chooses uses the existing board tools. An agent that does not choose gets its repo's board, which is the most sensible fallback and is said in the option's summary. The "Can agents switch boards?" card would only repeat the answer, so the step machine skips it for this option. Per repo and Per session still ask it. Named mode stays a Settings value: a saved `named` mode and the **Default board name** field keep working, and a 1.0 routing card still open at upgrade still accepts its Named answer.

### D2. The desktop pane card carries its own body and no recommendation

The Settings description keeps the full warning. The card gets its own body field in the registry, so the two no longer share text. Both answers are presented as fine, so the card has no Recommended badge and no why line; the own-browser answer is labelled as the default.

### D3. The theme card closes on a theme change or by hand

A new step sits between the first post and completion. The service records the saved theme the first time the watcher sees the card (a new `theme_baseline` column on the onboarding table) and closes the card when the saved theme differs. Onboarding cards are otherwise not completable by a human, so the human may mark this one done; the browser client and the response check allow `done` for the card's subject only. Without that, a person who does not want another theme would never see the "You're set up" FYI and Getting started would never archive.

### D4. Retired kinds step

Cards a 1.0 service posted are not rewritten. A kinds card still open at upgrade is treated as answered without applying it, and the board moves to the wake card.

### D5. Types are a UX word only

Changing REST paths, MCP fields, the `kinds` config key or error codes would break 1.0 consumers. Only text a person reads changes: Decide, Settings, errors shown in Settings, docs and the site. Docs say "type" in prose, show `kind` only in literal examples, and say once that the API calls a type a kind.

### D6. The settings digest ignores the theme

The theme is a live setting. Because the new card asks every new user to change it, the digest check that compares a running server's settings with the saved ones must ignore it.

## Risks

- The baseline is read on the first watcher pass, so a theme saved within the first 300 ms of the card appearing is not seen. A person cannot do this by hand.
- Dropping the pane recommendation removes the nudge toward the safer browser. The default is unchanged and Settings keeps the warning.
