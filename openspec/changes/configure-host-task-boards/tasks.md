## 1. Host task-board option

- [x] 1.1 Add `embed.TaskBoards` and `embed.Options.TaskBoards`, with validation in `api.TaskBoards.Validate`
- [x] 1.2 Pass the option through `server.New` and `api.MountWithRootRedirect` and render it into the Decide page
- [x] 1.3 Read the kind and prefix in `transport.js`, and hide the Tasks tab without a task kind

## 2. Tests

- [x] 2.1 Test that an unset option renders no task configuration and that a set option renders the escaped kind and prefix
- [x] 2.2 Test that `embed.New` rejects an invalid kind or prefix
- [x] 2.3 Move test fixtures to neutral kind, key and principal names, and run the integration browser test against an embedded host with task boards

## 3. Docs

- [ ] 3.1 Remove host-app names from the release guide, project context and Go comments
- [ ] 3.2 Document the scripts and Makefile targets in `docs/scripts.md` and link them from the README
- [ ] 3.3 Expand `RELEASE.md` into a step-by-step release guide and note the option in the release notes
