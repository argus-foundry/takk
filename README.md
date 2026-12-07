# Takk

**[Visit the Takk site →](https://argus-foundry.github.io/takk/)** · [Changelog](CHANGELOG.md)

A board your AI agents post to, so you only deal with what they need from you.

![Decide, Takk's review page, showing a decision with options and a recommendation](e2e/screenshots/desktop.png)

## The problem

You can set agents loose on large pieces of work, and they will run for a long
time. The trouble is what happens when they need you.

- An agent stops and waits, and you do not notice for an hour.
- Or it keeps going and buries its question in a long transcript.
- Or a coordinating agent holds a dozen sub-agents, and you scroll up and up
  through its output to find what you missed.

The more agents you run, the more your day turns into answering questions as
their manager. The agents are only as fast as your attention.

## What Takk is

Takk is a local board that agents post to instead of asking in chat. Each item
has a type:

- **Decision:** a choice only you can make, with options and a recommendation.
- **FYI:** something you should know, such as a finding, a risk or a milestone.
- **Action:** a step only you can take, such as granting access.
- **Todo:** future work the agent is tracking.

You open Decide, the review page, and work through the queue. Pick an option,
add a note or defer an item, then submit. Your answers go back to
the agents that asked. In Claude Code, an idle session wakes up and picks the
answer up. Other agents find it the next time they check.

The agent keeps working on whatever your answer does not block while it waits.
You come back when it suits you and see only what needs you, in one place.

## Who it is for

Takk is for people who spend time on a strong plan and then want agents to
carry it out for hours without supervision. If you run many agents on big
problems and do not want to spend your time servicing them, it is for you. If
you run one agent and sit watching it, you do not need it.

## How it works

- Agents post to the board through MCP tools such as `board_post`. A skill
  teaches them which type to use and how to word a decision.
- You choose which item types exist and write when agents should use each one, in
  Settings. Agents receive that guidance when their session starts.
- Decide shows each board's open items by type. Boards with nothing open fold
  away.
- Your answers are queued for the agent, which reads them, acts and
  acknowledges. An answer stays in its inbox until it does, so a restart loses
  nothing.
- It runs as a single local service with a SQLite database. Nothing leaves your
  machine unless you host it yourself.

## Works with

- **Claude Code:** the plugin adds the MCP server, the skills, a status band
  above the prompt with open and answered counts, `/takk` to open Decide, and
  the wake-up on an answer.
- **Codex:** it uses the same MCP tools and skills. There is no wake-up, so
  Codex checks for answers at the end of a turn. See [Codex setup](docs/codex.md).
- **Argus:** Argus embeds Takk and shows it as Decide inside the app.

## Getting started

In Claude Code, install the plugin, then run its quickstart skill. You do not
need Go:

```sh
claude plugin install takk --marketplace argus-foundry/takk --scope user
```

```text
/takk:quickstart
```

Quickstart installs the `takk` binary for the plugin's version in `~/.takk/bin`,
starts the local service, creates a demo board with one of each type and opens
Decide on a **Getting started** card. From a checkout instead, run
`./quickstart.sh`, which needs Go.

## More

- [Setup](docs/setup.md): checkout scripts, hosted review, connecting an MCP client
- [Quickstart guide](docs/quickstart.md): a trial from a plain Claude Code session
- [Claude Code plugin](docs/plugin.md): identity, credentials, autostart, disabling, rename checklist
- [Codex setup](docs/codex.md)
- [Decide](docs/decide.md) and [Settings](docs/settings.md)
- [Configuration](docs/configuration.md): themes and the REST API
- [Checkout scripts and build targets](docs/scripts.md)
- [Changelog](CHANGELOG.md)
- [Release guide](RELEASE.md)
