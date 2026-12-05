## Context

`internal/api/static/transport.js` names one host's task kind and matches its board external keys with a fixed pattern. `app.js` always shows a Tasks tab, and the rail adds a Tasks group for boards whose keys match. The Decide page's content security policy allows only same-origin scripts, so the server passes page configuration through `data-` attributes on `<body>`, as it already does for the return link, example prompt and host names.

## Goals and non-goals

- Goal: an embedding host enables task boards with one small option and keeps today's grouping, ordering and selection behavior.
- Goal: a standalone board shows no task concepts.
- Goal: invalid configuration fails at startup with a message that names the field.
- Non-goal: renaming the Tasks labels. "Task" is generic, and a partial label option would leave other strings unchanged.
- Non-goal: a standalone CLI setting for task boards.

## Decisions

### Option shape

`embed.Options.TaskBoards *embed.TaskBoards` with `Kind` and `ExternalKeyPrefix`. Nil disables task boards. Both fields are required when the option is set.

- `Kind` must be a namespaced custom kind key, such as `host/task`. Built-in kinds already have their own tabs.
- `ExternalKeyPrefix` must be 1 to 64 printable, non-space ASCII characters and must not end with a digit, so that the numeric suffix is unambiguous. A board belongs to the group when its external key is exactly the prefix followed by a positive integer without leading zeros, which keeps today's matching.

`embed.New` returns an error wrapping `embed.ErrInvalid` that names the invalid field.

### Page rendering

`api.TaskBoards` carries the validated values through `server.New` and `api.MountWithRootRedirect`. The Decide HTML gets `data-task-kind` and `data-task-key-prefix`, HTML-escaped, and both are empty when unset. `transport.js` reads them once at load. It matches keys with a prefix test and a numeric-suffix pattern instead of building a regular expression from host input.

### Tabs without task boards

`app.js` drops the Tasks tab from its tab list when no task kind is configured. Items of other custom kinds still appear under Other.

### Credential file names

The embedded workflow test asserted that a host-named token file was absent. The embed package never writes a credential file, since the host persists the administrator token. The assertion now checks that the data directory holds no `*.token` file, so no migration is needed.

## Risks and trade-offs

- An existing host that relied on the built-in kind and key format loses the Tasks tab and group until it sets the option. The host's release bump sets it, and the release notes call it out.
