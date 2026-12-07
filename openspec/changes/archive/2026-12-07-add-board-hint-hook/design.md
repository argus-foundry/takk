## Context

The mod already hooks `prompt.submit`, whose `origin.kind` names who sent a prompt, and which accepts extra context. The session transcript (JSONL) records the same provenance per row. Observed on Claude Code 2.1.337:

- Typed, queued and desktop messages: `type:"user"` with `origin.kind:"human"`.
- Typed during a running turn: `attachment.type:"queued_command"` with `origin.kind:"human"`.
- Automated turns: `origin.kind` of `task-notification`, `plugin`, `peer` or `auto-continuation`; scheduled wakeups have no origin, `promptSource:"system"` and `turnOrigin:"scheduled"`.
- Local commands, `!` shell input and Esc have no origin and start with `<command-name>`, `<bash-input>` or `[Request interrupted by user`.
- An AskUserQuestion answer is a tool result; one that timed out unanswered carries `toolUseResult.afkTimeoutMs`.

## Goals / Non-Goals

**Goals:** a hint on unattended turns, tunable from logs, with logic a second host can mirror.

**Non-Goals:** blocking, posting for the agent, hinting during a turn, Codex.

## Decisions

- **Decide from the transcript, not from state the mod keeps.** It survives reloads and resumes, and another host can run the same rules. `$.session.messages()` was rejected: it has no timestamps or provenance.
- **The hook's `origin.kind` says whether this turn is automated.** `composer`, `bridge`, `slack-ping`, `channel` and `sdk` are left alone, since a person or a host speaking for one sends them.
- **"Once per streak" is read back from the transcript.** The attached hint is recorded as a `hook_additional_context` row; any hint since the person's last message suppresses the away trigger.
- **Read the transcript tail.** Reads are capped at 4 MiB, so the mod prepends up to four chunks until it finds a message from the person. Beyond that, counts cover what was read.
- **Log by appending to an existing `server.log`.** No new API or CLI command. The mod never creates the file, because the service requires it to be mode 0600.

## Risks / Trade-offs

- The transcript format is not a published contract → unknown rows are ignored, and any failure means no hint.
- A host that types its own notices into the terminal records them as human → such a host must recognise its notices before applying these rules.
