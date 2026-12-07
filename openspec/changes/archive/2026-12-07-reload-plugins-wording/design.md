## Context

`takk update` runs the downloaded binary's `apply-update`, which replaces the installed binary and restarts a running older server.

## Goals / Non-Goals

**Goals:** one accurate closing line per outcome; `/reload-plugins` as the step in Claude Code.

**Non-Goals:** changing how an update is applied, or what `--check` looks up.

## Decisions

- The `update` process writes the closing line itself and drops the `apply-update` progress lines, which would repeat it. Errors still come through on standard error.
- It says "restarted the server" only when a server answers with the new release afterwards, so a stopped server, or one run by another installation, is not claimed.
- No restart fallback is kept: no case is known where `/reload-plugins` fails and a restart works.

## Risks / Trade-offs

- A session reloaded right after `claude plugin update` can still start the old binary while the new one downloads → the plugin guide says so, as it did for a restart.
