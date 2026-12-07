# Folders

`folders` owns folders, permissions and `LevelFor`, the one decision of who sees and changes a dashboard.

- Levels follow the role at read time; a role change rewrites no stored row.
- A shared folder with no permission rows is open at each person's role level; a folder with rows is invisible to anyone without a row who did not create it, and hides its dashboards everywhere.
- A grant lifts a Viewer or Commenter and never lowers anyone: the level is the higher of role and grant.
- Service accounts match no grant; a key sees a restricted folder only as an Admin or its creator.
- Each workspace has its own General folder, which `general_folder_id()` reads for the `folder_id` default of a statement's workspace, so a new workspace needs its General made with it.
- The `workspace_members_personal_folder` trigger makes a person's personal folder in the workspace of the membership row, when they join it.
- General is never restricted, renamed or deleted.
- `WithScope` narrows `Levels` to the listed folders, as a saved agent's run does, and never widens them.
- `KindOf` is the one place a folder's `kind` is decided, and `AllowedActions` the one list of what a caller may do with a folder.
- Folders sort by `(NOT personal, general, lower(title), id)` in `FolderFacts`, `ListFolderDetails`, `ListDashboardsByFolder` and `folderCursor`; change them together, since no test compares them.
- `Restricted` is the one place that turns `listed` and `admins_only` into `restricted`.

## Personal folders

- `LevelFor` reads the personal folder first: the owner has Edit whatever their role and nobody else sees it, Admins included.
- A personal folder has no permission rows and is never renamed, shared or deleted; service accounts have none.
- `MayMoveInto` is the one rule that a personal folder takes no moves; `ErrMoveIntoPersonal` maps to 409 `personal_folder`.

## Placement

- `pickCreationFolder` is the one default folder for every create: requested, else personal, else General, else 403.
- `ConfinementOf` is the one decision of what keeps content in Admins-only folders (`permanent`, `run_in_flight`).
- `AbortRestricted` sends the reason on `restricted_answer`; a bare `ErrRestrictedAnswer` is `permanent`.
- `confined` is sent only on the observation read envelope (`confinedJSON` in `internal/observations/http.go`), never in MCP tool results or lists.
