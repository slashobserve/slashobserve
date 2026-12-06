# Database

## Migrations

- `00001_baseline.sql` is the squashed schema; every change is a new numbered file after it.
- `Migrate` refuses a database that still has `goose_db_version` with `ErrNotUpgradable` before applying anything.
- `Migrate` holds its advisory lock polled with `pg_try_advisory_lock`, because a waiter blocked in `pg_advisory_lock` holds a snapshot that a `CREATE INDEX CONCURRENTLY` would wait for.
- An edition's extra migrations live in their own `extension.MigrationSet`, recorded in the version table `<prefix>migrations`, and every table they create is named with the set's prefix (`ee_` for Enterprise); never add one to core's `migrations/`.
  `Migrate` runs core's set first and then each extra set under the same lock; `ValidateMigrationSets` refuses an empty, malformed, overlapping or `slashobserve_`-prefixed prefix as `extension_invalid`, and a set's first run refuses a prefix that existing tables already use (`ErrPrefixInUse`).
  Table names inside a set's SQL are not parsed; the first-run check is what catches a collision with core's tables.
- `Open` refuses a direct URL that reaches another database (`ErrDirectURLMismatch`).
- Every new table is born with `workspace_id uuid NOT NULL REFERENCES workspaces DEFAULT current_setting('slashobserve.workspace_id')::uuid`, `ENABLE ROW LEVEL SECURITY` and one policy whose USING and WITH CHECK are `workspace_id = current_setting('slashobserve.workspace_id')::uuid`, or it goes on `Shared` in `dbtest/isolation.go` with a reason (no `workspace_id`, no policy); a partition follows its parent, and every goose version table is shared.
  `TestEveryTableIsInAWorkspaceOrListed` checks the catalog: the column is `uuid NOT NULL` with a foreign key to `workspaces`, row security is on, every policy has the shape above, and the app role is no superuser, has no `BYPASSRLS` and owns no table.
  `TestEveryTableKeepsAWorkspaceToItsOwnRows` checks the data: it runs each seed in `dbtest/seeds.go` for two workspaces, then as the app role each sees only its own rows, cannot change or delete the other's, is refused an insert naming the other, and fails without a workspace.
  A new table therefore needs a seed that inserts one row for the workspace `$1` (look up its parents with `its(<table>)`), placed after its parents' seeds, or the test fails with `add a seed for <table>`.
  The policy uses the raising `current_setting` (no `missing_ok`), so a statement without a workspace fails instead of seeing nothing.
  No `FORCE`: the owner login stays the maintenance identity and bypasses the policy, so `pg_dump`, migrations and the direct connection see every workspace.
- Converting an existing table adds `workspace_id` with the constant default `workspace.DefaultID` (no rewrite) and then `SET DEFAULT current_setting('slashobserve.workspace_id')::uuid` in the same migration, so inserts keep their text and land in the statement's workspace; its unique keys and the indexes its queries filter by gain `workspace_id` as their first column, and only conflict targets change in the queries.
  A key or index that already leads with the uuid of one row of a converted parent (`dashboard_id`, `folder_id`, an agent request id, a merged proposal id) keeps its columns, because that id already fixes the workspace; one that lists rows without such an id (annotations with no dashboard, dashboards by creator) leads with `workspace_id`.
  An insert on the owner path (a migration, raw SQL in a test) names `workspace_id`, because no workspace is set there.
- A view over a table in a workspace has `security_invoker = true` or a `<alias>.workspace_id = current_setting('slashobserve.workspace_id')::uuid` filter on every such table it reads, because a view otherwise runs with its owner's rights and bypasses the policy.
  The check takes a filter only as a top-level `AND` term of the `WHERE` of the query that reads the table, or of the `ON` of an inner or left join that brings it in, never under `OR` or `NOT`.
  Each view is checked on its own: Postgres reads an invoker view's tables as the current user even from inside an owner's view, and functions run as the caller, so only `SECURITY DEFINER` functions bypass the policy, and the check refuses every one.
- An edition checks its own tables from its own tests with `dbtest.IsolationProblems(t, d, dbtest.Tables{Shared: ...})` and `dbtest.IsolationRowProblems(t, d, dbtest.Tables{Shared: ..., Seeds: ...})`, passing its `Shared` tables, each with a reason, and a seed for each of its other tables, instead of adding them to core's.
- The pool floor is `max(16, 2*workers+8)` (`poolFloor` in `main.go`, `minPoolConns` here) unless the URL sets `pool_max_conns`.

## Workspace

- The database is reached only through the scoped path, and a context without a workspace is refused with `ErrNoWorkspace` before anything is sent.
  `Queries()`, `InTx`, `InTxWithSavepoints` and `ReadWithin` run `set_config('role', <app role>, true)` and `set_config('slashobserve.workspace_id', <workspace of the context>, true)` as one statement before the caller's statements (`scope`), so every pooled statement runs as the app role (no superuser, no `BYPASSRLS`, owns nothing) under the policies.
  Roles are cluster-wide, so the app role is per database, and only `AppRole(database)` names it; the docs' query computes the same name (`TestTheAppRoleIsNamedAsTheDocsComputeIt`).
  `Migrate` ends, under its lock, with `ensureAppRole`: it creates the role if missing, grants it to the pooled login, and grants it every table, view and sequence of the schema that lacks it and that the login owns or may grant; only when that succeeds does the scoped path switch roles, and otherwise it warns `app_role_unavailable` with the role and the step and runs as the login.
  `RowSecurityEnforced` measures `row_security_active` through the scoped path; `app` logs it and shows it as the `row_security` readiness detail.
- Row-level security guards against our own SQL forgetting its workspace, not against injected SQL: any statement can reset the role or the setting.
- `Queries()` sends the setting and the statement as one pgx batch, which Postgres runs as one implicit transaction, so a statement costs no extra round trip and the setting never outlives it, in every exec mode and behind PgBouncer in transaction mode.
  Statements from `Queries()` are separate transactions, as on the bare pool; use `InTx` when several must agree.
- A transaction sends the setting with its first statement, or before its first savepoint, because rolling a savepoint back would undo it.
- Only `internal/db` opens or holds a connection (`TestOnlyTheDatabasePackageReachesAConnection`).
  The direct connection is the owner path: it serves only the migrator, the app role step, `WithSessionLock`, `Listen`, `ExecOutsideTransaction`, `InOwnerTx` and `ReadAcrossWithin`, and none of them sets a workspace or the role.
  `ReadAcrossWithin` is a read-only, time-bounded transaction over every workspace, which only the audit export's `Since` uses; the one `audit_export_cursor` row is shared and read and written through `InOwnerTx`.
  A statement that needs the owner's rights (DDL, `ATTACH PARTITION`, as `AddAuditPartition` does) goes through `InOwnerTx` or `ExecOutsideTransaction`, never the pooled path.
- An advisory lock key never repeats across workspaces: `WithSessionLock` adds the context's workspace to its key and refuses a context without one, and a lock query over a name an Admin or a client chooses takes `workspace.LockKey(ctx, name)` as its argument.
  The default workspace keeps exactly the key servers before workspaces used (`workspace.Qualify`), so a rolling upgrade's old and new servers still exclude each other; only another workspace's key carries its id.
  A key over a row id needs nothing, ids being unique; a fixed key (`agent_requests:claim`, `:observe`, `:suggest`) guards a count or a queue that row-level security makes per workspace, so its caller passes `workspace.LockKey(ctx, name)` too.
- `Config.TestWorkspace` is set only by `dbtest`, so tests may pass `t.Context()`; production never sets it.
  Because tests therefore cannot catch a production context without a workspace, `TestOnlyListedCodeStartsAContextWithoutAWorkspace` (`internal/workspace`) lists every `context.Background` and `context.TODO` outside tests with its reason.
- `dbtest.New` runs the app role step, so tests run as the database's app role; a test that creates a table afterwards grants it to `d.AppRole()` (or runs `EnsureAppRole` again) before using it through the pool, and `dbtest.NewOwnedByLogin` gives a database owned by a login that is not a superuser, with the role granted by an admin, created by the login, or missing.

## Spec-derived SQL functions

- `dashboard_versions.datasource_uids` is generated from `observespec_datasource_uids(spec)`.
  When the Spec moves datasources, replace the function in a new migration that then runs `UPDATE dashboard_versions SET spec = spec`.
- `observespec_search_text` and `observespec_search_code` follow the Spec shape the same way, and `message_search_text` follows the mention syntax of `threads`.
- Full-text search uses the GIN expression indexes over the `*_search_vector` functions; a query uses an index only when it calls the same function on the same columns.
- A function an index expression reaches calls only built-ins or declares `SET search_path FROM CURRENT`, because index maintenance and `pg_restore` run with a `pg_catalog`-only path.
- Changing one is a new migration with `CREATE OR REPLACE FUNCTION` and a `REINDEX INDEX` of every index that reaches it.
- The five per-kind search functions declare `COST 1000`, or the planner evaluates them on every version before joining to the latest.
- `search_vector` joins its six parts with a one-lexeme gap, so a phrase never matches across two parts.

## Query terms

- `query_terms` holds one row per dashboard (latest version) or observation, written by their single writers and cascaded on delete; `dashboard_id` and `observation_id` are exclusive by `query_terms_subject_check`, and `subject_id` (generated) carries the one unique key, so `termsindex.Write` is the one upsert for both kinds.
- A row is replaced only for a higher `(version, extractor)`, and a subject with no row, or an older `extractor`, is what the backfill picks.

## Folders in SQL

- `dashboards.folder_id` defaults to General through `general_folder_id()`, which reads only the statement's workspace's General (the first workspace's on the owner path), so a workspace needs its General folder made with it.
- The `workspace_members_personal_folder` trigger makes the person's personal folder in the workspace of the membership row, so a person joining a workspace gets theirs then.
  `workspace_members` holds each person's role, role source, role group and manual role per workspace, and `user_invites` belong to a workspace; a person with no membership has no role there, and `GetUserPrincipal` joins the membership so such a person has no principal.
  `users.role*` stay for one release only as a copy of the first workspace's membership, written by `auth.Service.writeRole` through `MirrorFirstWorkspaceMembership`, and the next release drops them.
  `users_personal_folder_contents` with `ON DELETE CASCADE` removes the contents of the person's personal folders, and a trigger on the pooled path sees only one workspace, so removing a person runs on the owner path (`InOwnerTx`).
- `dashboards.folder_id` is a composite foreign key `(workspace_id, folder_id)` to `folders (workspace_id, id)`, and a dashboard's versions, annotations, imports, stars, file records, health checks, views and viewers reference `dashboards (workspace_id, id)` the same way.
  `dashboard_versions (dashboard_id, version)` and the foreign keys that name it stay plain, since the dashboard id already fixes the workspace.
- An observation's blocks, snapshots, RCAs, outputs, pins, evidence pins and findings reference `observations (workspace_id, id)` the same way, and a finding's `ON DELETE SET NULL` names only its own column (`SET NULL (annotation_id)`), because a composite key would otherwise null `workspace_id`.
- A public request has no signed-in workspace: `public.Handler.InLinkWorkspace` runs the token's hash lookup on the pooled path in each workspace the server serves, or only in the named one under a base (row-level security shows each only its own links), takes the first hit and puts that workspace on the request context before any other query.
  A token it does not find, or one in a workspace the server does not serve, leaves the served default workspace, which then finds nothing and answers 404.
- A run's links (`agent_requests` to its dashboard, chat, observation, block, finding and the run it continues, retries or re-runs; builds, sessions and tokens to the run; chats to their dashboard and observation; proposals and revisions to the dashboard, run and proposal; the dashboard versions, `created_run_id`, observation, block, RCA and snapshot `run_id` and pins that name a run) are composite on `(workspace_id, id)`, with `agent_requests`, `chats`, `proposals` and `findings` carrying that unique key.
  `threads` and `thread_messages` carry the same unique key, and the links to them (a run's `comment_id` and `thread_message_id`, a message's thread, reply, run and block, a mention's message, a read's thread, and a thread's dashboard, annotation, observation, block, finding and proposal) are composite too.
  `threads.dashboard_id` is pinned by `(workspace_id, dashboard_id)`, which is why `(dashboard_id, version)` into `dashboard_versions` may stay plain: a thread cannot name another workspace's dashboard, so neither its version.
- A message's client key is `(workspace_id, author_kind, author_id, client_id)`.
  The keys and indexes that already lead with a parent's uuid keep their columns by the rule under "Converting an existing table": the `thread_mentions (message_id, ...)` unique keys, the `thread_reads` primary key `(user_id, thread_id)` and the listing indexes of `threads` and `thread_messages` by dashboard, observation or thread, because that id already fixes the workspace.
  `thread_mentions_user_idx` stays user-led for a second reason: the user cascade runs on the owner path across workspaces, and no query lists mentions or reads by user alone.
  `thread_mentions` also has a plain `(workspace_id, message_id)` index (`thread_mentions_message_idx`, built concurrently), because its keys are partial and the composite cascade from `thread_messages` would otherwise scan the table.
  A mention's `agent_service_account_id` is a composite key to `service_accounts`, and its user key stays plain because `users` is shared; its `agent_grant_id` is a composite key to `oauth_grants (workspace_id, id)`.
- `oauth_codes`, `oauth_grants` and `oauth_tokens` are in a workspace, `oauth_clients` is shared because dynamic client registration is per install, and `oauth_requests` is shared because a connection request is made before its workspace is chosen (migration 00052): a grant, not a client, carries the workspace, so a grant's, code's and request's `client_id` and every `user_id` stay plain.
  Codes and tokens stay on their hash keys; `oauth_grants (workspace_id, id)` is the unique key their `grant_id` and a mention's `agent_grant_id` reference, `oauth_grants_live_idx` leads with `(workspace_id, client_id, user_id)`, and the expiry and grant-listing indexes lead with `workspace_id`.
  `oauth_grants_user_idx` stays user-led for the users cascade, and with a handful of grants a person holds, the policy's filter on top of it needs no workspace-led twin.
  A statement that deletes from a shared table by what the workspace tables hold must run on the owner path, because a pooled one sees only its own workspace and the foreign keys cascade across all of them: the `oauth_clients` and `agent_workers` prunes are install-level jobs on `InOwnerTx`.
- A run's client key is `(workspace_id, requested_by_kind, requested_by_id, client_id)`, so the same client id enqueues once in each workspace; the `ON CONFLICT` targets name it.
- A migration that converts a big table builds every index it needs in a `-- +goose NO TRANSACTION` file first: `CREATE INDEX CONCURRENTLY` (each preceded by `DROP INDEX CONCURRENTLY IF EXISTS`, since an interrupted build leaves an invalid index) of the new `(workspace_id, ...)` listing indexes under a `_ws_idx` name and of the `(workspace_id, id)` unique indexes under their final constraint name.
  The transactional file only renames them over the old indexes, drops the old ones and attaches the keys with `ADD CONSTRAINT ... UNIQUE USING INDEX`, so nothing builds an index while it holds ACCESS EXCLUSIVE; its Down renames them back and recreates the old definitions.
- `activity (workspace_id, seq)` is unique, and `access_requests.activity_seq` and `inbox_item_states.seq` reference it, with the other keys of those tables and `activity.folder_id`, as composite keys; `inbox_cursors` is keyed `(workspace_id, user_id)`, so a person has one cursor in each workspace.
  Their keys to `users` stay plain, since `users` is shared.
- `audit_events` has `workspace_id` on its parent table (a partition follows it) and a policy, but no foreign key to `workspaces`, and its indexes stay as they are, so a workspace's removal never scans the trail; it is the one table on `NoWorkspaceKey` in `dbtest/isolation.go`, which exempts a table from the foreign key only, with a reason, and fails if that table gains one.
  The audit writer queue mixes workspaces, so it writes on the owner path with the workspace on each row (`InsertAuditEvents`, one multi-row insert, because `COPY` is refused under row-level security), and an event whose context has no workspace goes to the default one.
- Folders sort by `(NOT personal, general, lower(title), id)` in `FolderFacts`, `ListFolderDetails`, `ListDashboardsByFolder` and `folderCursor`; change them together.
