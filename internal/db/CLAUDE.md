# Database

## Migrations

- `00001_baseline.sql` is the squashed schema; every change is a new numbered file after it.
- `Migrate` refuses a database that still has `goose_db_version` with `ErrNotUpgradable` before applying anything.
- `Migrate` holds its advisory lock polled with `pg_try_advisory_lock`, because a waiter blocked in `pg_advisory_lock` holds a snapshot that a `CREATE INDEX CONCURRENTLY` would wait for.
- An edition's extra migrations live in their own `extension.MigrationSet`, recorded in the version table `<prefix>migrations`, and every table they create is named with the set's prefix (`ee_` for Enterprise); never add one to core's `migrations/`.
  `Migrate` runs core's set first and then each extra set under the same lock; `ValidateMigrationSets` refuses an empty, malformed, overlapping or `slashobserve_`-prefixed prefix as `extension_invalid`, and a set's first run refuses a prefix that existing tables already use (`ErrPrefixInUse`).
  Table names inside a set's SQL are not parsed; the first-run check is what catches a collision with core's tables.
- `Open` refuses a direct URL that reaches another database (`ErrDirectURLMismatch`).
- A new table has a `workspace_id` column, forced row-level security and only policies comparing `workspace_id` with `current_setting('slashobserve.workspace_id')`, or a place on a list in `dbtest/isolation.go` (`TestEveryTableIsInAWorkspaceOrListed`); a partition follows its parent, and every goose version table is shared.
- An edition checks its own tables with `dbtest.IsolationProblems(t, d, dbtest.Unconverted{...})`, passing its lists from its own tests instead of adding them to core's.
- The pool floor is `max(16, 2*workers+8)` (`poolFloor` in `main.go`, `minPoolConns` here) unless the URL sets `pool_max_conns`.

## Workspace

- The database is reached only through the scoped path, and a context without a workspace is refused with `ErrNoWorkspace` before anything is sent.
  `Queries()`, `InTx`, `InTxWithSavepoints` and `ReadWithin` run `set_config('slashobserve.workspace_id', <workspace of the context>, true)` before the caller's statements.
- `Queries()` sends the setting and the statement as one pgx batch, which Postgres runs as one implicit transaction, so a statement costs no extra round trip and the setting never outlives it, in every exec mode and behind PgBouncer in transaction mode.
  Statements from `Queries()` are separate transactions, as on the bare pool; use `InTx` when several must agree.
- A transaction sends the setting with its first statement, or before its first savepoint, because rolling a savepoint back would undo it.
- Only `internal/db` opens or holds a connection (`TestOnlyTheDatabasePackageReachesAConnection`).
  The direct connection serves only the migrator, `WithSessionLock`, `Listen` and `ExecOutsideTransaction`, and none of them sets a workspace.
- An advisory lock key never repeats across workspaces: `WithSessionLock` adds the context's workspace to its key and refuses a context without one, and a lock query over a name an Admin or a client chooses takes `workspace.LockKey(ctx, name)` as its argument.
  The default workspace keeps exactly the key servers before workspaces used (`workspace.Qualify`), so a rolling upgrade's old and new servers still exclude each other; only another workspace's key carries its id.
  A key over a row id needs nothing, ids being unique; a fixed key (`webhooks`, `datasources:count`, `mcp_sources:count`, `outbound_domains`, `agent_requests:claim`, `:observe`, `:suggest`) is still one key for every workspace in its query text, and it guards a count or a queue that row-level security makes per workspace, so converting its table adds the workspace to the key in SQL.
- `Config.TestWorkspace` is set only by `dbtest`, so tests may pass `t.Context()`; production never sets it.
  Because tests therefore cannot catch a production context without a workspace, `TestOnlyListedCodeStartsAContextWithoutAWorkspace` (`internal/workspace`) lists every `context.Background` and `context.TODO` outside tests with its reason.

## Spec-derived SQL functions

- `dashboard_versions.datasource_uids` is generated from `observespec_datasource_uids(spec)`.
  When the Spec moves datasources, replace the function in a new migration that then runs `UPDATE dashboard_versions SET spec = spec`.
- `observespec_search_text` and `observespec_search_code` follow the Spec shape the same way, and `message_search_text` follows the mention syntax of `threads`.
- Full-text search uses the GIN expression indexes over the `*_search_vector` functions; a query uses an index only when it calls the same function on the same columns.
- A function an index expression reaches calls only built-ins or declares `SET search_path FROM CURRENT`, because index maintenance and `pg_restore` run with a `pg_catalog`-only path.
- Changing one is a new migration with `CREATE OR REPLACE FUNCTION` and a `REINDEX INDEX` of every index that reaches it.
- The five per-kind search functions declare `COST 1000`, or the planner evaluates them on every version before joining to the latest.
- `search_vector` joins its six parts with a one-lexeme gap, so a phrase never matches across two parts.

## Folders in SQL

- `dashboards.folder_id` defaults to General through `general_folder_id()`.
- The `users_personal_folder` trigger makes each person's personal folder, and `users_personal_folder_contents` with `ON DELETE CASCADE` removes its contents with the user.
- Folders sort by `(NOT personal, general, lower(title), id)` in `FolderFacts`, `ListFolderDetails`, `ListDashboardsByFolder` and `folderCursor`; change them together.
