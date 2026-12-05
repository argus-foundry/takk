## MODIFIED Requirements

### Requirement: Integration review navigation

Decide SHALL traverse visible boards using parent board metadata, sibling sort order, and a stable board-ID tie-breaker. It SHALL show titles and exclude hidden boards. Boards with unresolved items SHALL remain reachable, including deferred work. A visible empty ancestor SHALL appear as a nonselectable header while it has a listed descendant. The selected board SHALL remain visible until navigation or lost authorization. Rail and tab counts SHALL reflect each local category and complete queued closures. An explicitly requested authorized board may be empty. A focused item SHALL select its owner and category.

When the embedding host configures task boards, boards whose external key is the host's configured task-board prefix followed by a positive integer without leading zeros SHALL appear in a flat Tasks group after the team boards, sorted by title with a board-ID tie-breaker. Board selection and drafts SHALL remain keyed by the Takk board ID if the owner changes its name or moves to the team rail. Without host task boards, Decide SHALL show no Tasks group and SHALL place every board in the team hierarchy.

#### Scenario: Board hierarchy through a trusted proxy

- **WHEN** a human exchanges a launch ticket on an allowed same-path proxy origin with visible nested boards, hidden boards, and a session return link
- **THEN** all requests stay on that origin, the rail follows the visible hierarchy and order, and the page exposes the session return link.

#### Scenario: Task-owned boards

- **WHEN** the host configures task boards and both team and task boards are available
- **THEN** the Tasks group follows the team hierarchy and uses each task board’s current title.

#### Scenario: No host task boards

- **WHEN** no task boards are configured and a board's external key looks like a task-board key
- **THEN** Decide shows no Tasks group and lists that board in the team hierarchy.

### Requirement: Read-only integration tasks

When the embedding host configures task boards, Decide SHALL show the host's task kind in a Tasks tab, with task state, blocker details, release readiness, PR link and evidence summary from the item and kind fields. Tasks SHALL have no response, annotation or defer controls. The tab SHALL keep finished items behind a Show finished control and render Done and Dropped outcomes with expandable notes. Task launch focus SHALL select the owning board and Tasks tab, enabling history and expanding the item when finished. Without host task boards, Decide SHALL show no Tasks tab.

#### Scenario: Inspect a task with a queued response

- **WHEN** the human focuses an active or finished Task with a response queued on another tab
- **THEN** task inspection and history leave the response intact and add no task response.

#### Scenario: Standalone tabs

- **WHEN** a human opens Decide on a board without host task boards
- **THEN** the tab strip shows Decisions, FYIs, Actions and Todos, and no Tasks tab.
