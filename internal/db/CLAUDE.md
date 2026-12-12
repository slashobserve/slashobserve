# Database

## Migrations

- `00001_baseline.sql` is the squashed schema; every change is a new numbered file `NNNNN_snake_case.sql` after it, and a merged migration is never edited.
- An edition's extra migrations live in their own `extension.MigrationSet`, in the version table `<prefix>migrations`, and every table they create is named with the set's prefix (`ee_` for Enterprise); never add one to core's `migrations/`.
  `Migrate` runs core's set first and then each extra set under the same lock, and a set's first run refuses a prefix that existing tables already use (`ErrPrefixInUse`), the only check on a collision, since table names inside a set's SQL are not parsed.
- Every new table is born with `workspace_id uuid NOT NULL REFERENCES workspaces DEFAULT current_setting('slashobserve.workspace_id')::uuid`, `ENABLE ROW LEVEL SECURITY` and one policy whose USING and WITH CHECK are `workspace_id = current_setting('slashobserve.workspace_id')::uuid`, or it goes on `Shared` in `dbtest/isolation.go` with a reason (no `workspace_id`, no policy); a partition follows its parent and every goose version table is shared.
  `TestEveryTableIsInAWorkspaceOrListed` checks the catalog, including that the app role is no superuser, has no `BYPASSRLS` and owns no table, and that every view has `security_invoker` or filters each table in a workspace it reads as a top-level `AND` term, and that no function is `SECURITY DEFINER`.
  `TestEveryTableKeepsAWorkspaceToItsOwnRows` runs each seed in `dbtest/seeds.go` for two workspaces, so a new table needs a seed that inserts one row for the workspace `$1` (parents through `its(<table>)`, placed after their seeds), or it fails with `add a seed for <table>`.
  The policy uses the raising `current_setting` (no `missing_ok`), so a statement without a workspace fails instead of seeing nothing.
  No `FORCE`: the owner login stays the maintenance identity and bypasses the policy, so `pg_dump`, migrations and the direct connection see every workspace; an insert on the owner path (a migration, raw SQL in a test) therefore names `workspace_id`.
- A foreign key between two tables in a workspace is composite `(workspace_id, id)` onto the parent's unique key, so a row cannot name another workspace's parent, and `ON DELETE SET NULL` on it names only its own column (`SET NULL (annotation_id)`), or it nulls `workspace_id`; a key to `users` stays plain, `users` being shared.
  `TestEveryKeyBetweenTablesInAWorkspaceNamesTheWorkspaceOrIsListed` allows a plain one only in `pinnedKeys`, when the same table also holds a composite key on `(workspace_id, that uuid)` (the test checks it); there are no other exceptions, and `TestAChildRowCannotNameAnotherWorkspacesParent` shows the refusal for the agent triggers, their firings, evidence pins, an agent request's committed version and an observation's run.
- Deleting a conversation must clear `runs.thread_id` of its runs first or in the same statement (`threads_cleared` in `DeleteChatsEmptiedByDashboardDelete`), since `runs_conversation_id_fkey` nulls only `conversation_id` and `runs_thread_requires_conversation_check` then fails the delete with 23514; a key's `SET NULL` column list cannot name a column outside that key.
- An index or unique key leads with `workspace_id` when its queries list rows without a parent's uuid (annotations with no dashboard, dashboards by creator) and keeps its columns when it leads with one (`dashboard_id`, `thread_id`), since that id already fixes the workspace; a client key is `(workspace_id, author_kind, author_id, client_id)` and `ON CONFLICT` targets name it.
- A migration that adds indexes to a big table builds each in a `-- +goose NO TRANSACTION` file first with `CREATE INDEX CONCURRENTLY` (preceded by `DROP INDEX CONCURRENTLY IF EXISTS`, since an interrupted build leaves an invalid one) and the transactional file renames them over the old ones, so nothing builds an index while it holds ACCESS EXCLUSIVE.
- Deleting an answer's `run_outputs` row deletes the messages anchored to it by `refs.anchor.finding_id` (trigger `run_outputs_delete_answer_messages`, through `messages_anchor_finding_idx`), so no path that deletes an answer, from a dashboard, an observation, a run or a person, cleans up its thread itself (`answer_threads_test.go`).
- An edition checks its own tables from its own tests with `dbtest.IsolationProblems(t, d, dbtest.Tables{Shared: ...})` and `dbtest.IsolationRowProblems(t, d, dbtest.Tables{Shared: ..., Seeds: ...})`, passing its `Shared` tables with a reason and a seed for each other table, never adding them to core's.
- The pool floor is `max(16, 2*workers+8)` (`poolFloor` in `internal/app/app.go`, `minPoolConns` here) unless the URL sets `pool_max_conns` (`TestPoolFloorGrowsWithTheWorkers`).

## Workspace

- The database is reached only through the scoped path, and a context without a workspace is refused with `ErrNoWorkspace` before anything is sent.
  `Queries()`, `InTx`, `InTxWithSavepoints` and `ReadWithin` run `set_config('role', <app role>, true)` and `set_config('slashobserve.workspace_id', <workspace of the context>, true)` before the caller's statements (`scope`), so every pooled statement runs as the app role under the policies.
  Roles are cluster-wide, so the app role is per database and only `AppRole(database)` names it (`TestTheAppRoleIsNamedAsTheDocsComputeIt`).
  `Migrate` ends, under its lock, with `ensureAppRole`; only when it succeeds does the scoped path switch roles, and otherwise it warns `app_role_unavailable` and runs as the login, which `RowSecurityEnforced` and the `row_security` readiness detail show.
- Row-level security guards against our own SQL forgetting its workspace, not against injected SQL: any statement can reset the role or the setting.
- `Queries()` sends the setting and the statement as one pgx batch, so a statement costs no extra round trip and the setting never outlives it, in every exec mode and behind PgBouncer; its statements are separate transactions, so use `InTx` when several must agree.
  A transaction sends the setting with its first statement, or before its first savepoint, because rolling a savepoint back would undo it.
- Only `internal/db` opens or holds a connection (`TestOnlyTheDatabasePackageReachesAConnection`).
  The direct connection is the owner path: it serves only the migrator, the app role step, `WithSessionLock`, `Listen`, `ExecOutsideTransaction`, `InOwnerTx` and `ReadAcrossWithin`, and none of them sets a workspace or the role.
  A statement that needs the owner's rights (DDL, `ATTACH PARTITION` as `AddAuditPartition`, a delete from a shared table by what workspace tables hold, such as the `oauth_clients` prune and the agent workers' prune of `presence`, or removing a person, whose personal-folder cascade a pooled trigger would see only in one workspace) goes through `InOwnerTx` or `ExecOutsideTransaction`, never the pooled path.
  `ReadAcrossWithin` is a read-only, time-bounded transaction over every workspace, which only the audit export's `Since` and the install trail use, each naming its `scope`.
  The audit writer queue mixes workspaces, so it writes on the owner path with the workspace on each row (`InsertAuditEvents`, one multi-row insert, since `COPY` is refused under row-level security), and an event whose context has no workspace goes to the default one.
  `audit_events` is the one table on `NoWorkspaceKey` (no foreign key to `workspaces`, so removing a workspace never scans the trail); an install row has `workspace_id` null and `scope = 'install'` (`audit_events_scope_check`), so the policy hides it from every workspace and only the owner path reads it; `audit_events_install_insert` lets a workspace's transaction insert one, so an install event commits with the change it records, and `install_audit_events` is no longer read or written.
- An advisory lock key never repeats across workspaces: `WithSessionLock` adds the context's workspace to its key and refuses a context without one, and a lock query over a name an Admin or a client chooses, or over a count or queue that row-level security makes per workspace (`agent_requests:claim`, `:observe`, `:suggest`), takes `workspace.LockKey(ctx, name)` as its argument; a key over a row id needs nothing.
  The default workspace keeps the key servers before workspaces used (`workspace.Qualify`), so a rolling upgrade's old and new servers still exclude each other (`TestLockKeysOfTwoWorkspacesNeverMeet`).
- `Config.TestWorkspace` is set only by `dbtest`, so a test may pass `t.Context()`; `TestOnlyListedCodeStartsAContextWithoutAWorkspace` (`internal/workspace`) lists every production `context.Background` and `context.TODO` with its reason, since tests cannot catch one.
- `dbtest.New` runs the app role step, so a test that creates a table afterwards grants it to `d.AppRole()` (or runs `EnsureAppRole` again) before using it through the pool; `dbtest.NewOwnedByLogin` gives a database owned by a login that is not a superuser.
- `workspace_members` holds each person's role per workspace, and a person with no membership has no role there and no principal (`GetUserPrincipal` joins it).
  A pending invite is a row of the same table with `state = 'invited'`, an email and no `user_id` (key `id`, unique `(workspace_id, user_id)`), so every read of members names `state = 'active'`; accepting one is one update that fills `user_id` and sets `active` (`AcceptInvite`).
  `users.role*` stay only as a copy of the first workspace's membership (`MirrorFirstWorkspaceMembership`, called by `auth.Service.writeRole`); read the membership, never them.

## Spec-derived SQL functions

- `dashboard_versions.datasource_uids` is generated from `observespec_datasource_uids(spec)`.
  When the Spec moves datasources, replace the function in a new migration that then runs `UPDATE dashboard_versions SET spec = spec`.
- `observespec_search_text` and `observespec_search_code` follow the Spec shape the same way, and `message_search_text` follows the mention syntax of `conversations`.
- Full-text search uses the GIN expression indexes over the `*_search_vector` functions; a query uses an index only when it calls the same function on the same columns.
- A migration that redefines `schema_problems()` starts from the latest definition, not from an older migration's copy, and updates `schemaProblemRules` in `internal/db/schema_problems_rules_test.go` for each rule it adds or drops (`TestSchemaProblemsKeepsExactlyTheRulesListedBesideThisTest`).
- Changing a function an index reaches is a new migration with `CREATE OR REPLACE FUNCTION` and a `REINDEX INDEX` of every index that reaches it.
- A function an index reaches that calls another function declares `SET search_path FROM CURRENT`, because index maintenance and `pg_restore` run with a `pg_catalog`-only path (`TestEveryFunctionAnIndexReachesThatCallsAnotherDeclaresItsSearchPath`).
- Every `*_search_vector` function declares `COST 1000`, or the planner evaluates it on every version before joining to the latest (`TestEverySearchVectorFunctionDeclaresCost1000`).
- `search_vector` joins its six parts with a one-lexeme gap, so a phrase never matches across two parts.
- `SearchWorkspace` finds a comment in `messages` through `messages_search_idx`: only a sent message of a shared conversation whose dashboard or observation the caller may read, or whose thread root names a readable annotation in `refs.anchor.annotation_id`; a private chat, a queued message and an answer-anchored thread are never found (`TestSearchFindsAMessageOnlyInASharedConversationOfASubjectTheCallerMayRead`).

## Query terms

- `query_terms` holds one row per dashboard (latest version) or observation, written by their single writers and cascaded on delete; `dashboard_id` and `observation_id` are exclusive by `query_terms_subject_check`, and `subject_id` (generated) carries the one unique key, so `termsindex.Write` is the one upsert for both kinds.
- A row is replaced only for a higher `(version, extractor)`, and a subject with no row, or an older `extractor`, is what the backfill picks.
