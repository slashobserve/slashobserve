# Backend conventions

Rules for `internal/` and `cmd/`.
The rules for `pkg/` are in the root `CLAUDE.md`.

## Nested guides

Package rules live next to the code and load when a file there is read.

- `agent/CLAUDE.md`: tools, run offering, wording variants, roles, build placement, prompts.
- `revisions/CLAUDE.md`: the run queue, leases, `claim_epoch` fences, commit markers, cancel, retry, continue, who may start and read a run.
- `runsession/CLAUDE.md`: the run session, its locks, usage and cost.
- `claims/CLAUDE.md`: claimers, offers and release.
- `dashboards/CLAUDE.md`: versions, saves, builds, rebase and `unverified`.
- `queryproxy/CLAUDE.md`: slots, caches and the nine routes that run queries outside a saved Spec.
- `datasource/CLAUDE.md`: transports, health and datasource references.
- `db/CLAUDE.md`: migrations, search functions and the direct connection.
- `activity/CLAUDE.md`: the activity log, its owner locks and the inbox.
- `folders/CLAUDE.md`: folder kinds, personal folders and moves.
- `threads/CLAUDE.md`: comments, asks, mentions and run replies.
- `findings/CLAUDE.md` and `observations/CLAUDE.md`: answers, observations and RCAs.
- `inboundmcp/CLAUDE.md`: MCP sources and tool approval.
- `server/CLAUDE.md`: CSP, compression, `/mcp` and `show_panel`, process phases.
- `harness/CLAUDE.md`: the built-in agent's supervisor and LLM settings.
- `health/CLAUDE.md`: the dashboard health job.
- `config/CLAUDE.md`: run and model settings.

## Packages

Only packages whose purpose the name does not make obvious.

- `app`: `Run(ctx, extension.Set)` assembles and serves the server; `cmd/slashobserve-server` only dispatches the subcommands and hands over the build version.
  An edition's jobs register before the scheduler starts and its loops stop together with the server; a failing `Configure` or `Start` is logged by code only, never its text.
  A job, mount path or readiness name the server already uses, or a route it already serves, stops startup as `extension_invalid` (`newHandler`).
  The edition gets a copy of the public URL.
- `config`: the only reader of `SLASHOBSERVE_*` environment variables (`config.Load`; an edition gets only `SLASHOBSERVE_EE_*` through `config.EditionLookup`); process settings stay in `Config`, workspace settings are defined in `config/workspace.go`.
- `workspacesettings`: the one writer of `workspace_settings` and the reader of a workspace's settings (`For(ctx)`) and limits (`limit.*` rows, capped by `config.Capped`; `MayChangeLimits` is the one place that decides who may change a limit); `app` seeds the environment's values into the first workspace at start (`config/CLAUDE.md`).
- `actor`: who made a write; `Label` and `ClientName` are the only place an actor or an MCP client name becomes display text.
- `logattrs`: turns an error into log attributes that are safe to write.
- `llm/pricing`: the one model price table; a model without a complete price is never priced as zero.
- `ratelimit`: the in-process fixed-window limits (`Window`, at most 10000 keys a window, counted and timed apart for each workspace of the context), `Gate` (a caller's own limit before the total, so one caller never spends the total; the total is `NewShared`, one count for every workspace, since it divides a process and fleet cap; the sign-in, key-miss and CLI token limits are `NewShared` too, since they are the install's) and `ClientKey` (an IPv6 address counts by its /64).
  An unauthenticated endpoint keys its limit on the client address resolved through `SLASHOBSERVE_TRUSTED_PROXIES`: gin's `ClientIP`, or the audit scope's `IP` behind a `server.Options.Mounts` handler.
- `fleet`: each server's heartbeat (times from Postgres only) and `Share(total)`, the one rule for dividing a fleet-wide total among live servers.
- `tctest`: every testcontainer start in tests goes through its ryuk retry.
- `forbidden`: the `forbidden_role` code and its 403 texts, a leaf package for the CLI.
- `egress`: the only fetcher of user-supplied URLs; never fetch one with your own `http.Client`.
  `egress/allowlist/` holds the outbound domain table and the `SLASHOBSERVE_OUTBOUND_DOMAINS` lock.
  `Client.PrivateCallTripper` allows `http` and private addresses, and only an MCP source provisioned with `allowPrivate` reaches it, never the API, CLI or web.
  `egress.MetadataOrLinkLocal` is the one list of link-local and cloud metadata addresses; every dialer refuses it, the private one and `datasource.NewDialer` included.
- `sealed`: the only place a stored secret is sealed or opened (one HKDF purpose per kind, the owning row's id as additional data). A `Key` is the install key (`SLASHOBSERVE_SECRET_KEY`); a `DataKey` is a workspace's key and adds a version header. Callers hold a `sealed.Sealer`, never a key.
- `secretkeys`: the `Sealer` that every caller gets (`Keyring`): each workspace's data key, sealed by the install key in `workspace_secret_keys`, found from the ctx workspace. `Ensure` makes and caches a workspace's active key and must run for every served workspace before anything seals, because `Seal` reads only the cache and never touches the database (callers seal inside their own transactions). `Reseal` and `Rotate` re-seal stored secrets, reading the active key inside each table's locked transaction. A lookup failure is `sealed.ErrKeyLookup`, never `ErrUnreadable`: callers retry or skip and never record it as lost credentials. A new sealed column needs an entry in `columns` in `reseal.go`.
- `drafthttp`: `POST /datasources/{uid}/draft-query`, the HTTP face of `tools.Registry.DraftQuery`; drafts are synchronous, stored nowhere, capped in process and by `draftbudget`, which counts per workspace through `draft_query_spend.workspace_id` under the bare principal key.
- `drafts`: the in-memory queue whose model turns the harness answers through `claim_draft` and `finish_draft`; no listening harness answers `agent_unavailable` before anything is read.
- `modellists`: the in-memory queue whose provider model lists the harness answers through `claim_model_list` and `finish_model_list`; the server never calls a provider's list itself, and no listening harness answers `listing.ErrUnavailable`.
- `tailhttp`: the SSE live tail; one poller per stream, 5 per person, no query slot.
- `tracecompare`: the pure ranking shared by `trace-compare` and `compare_traces`.
- `lifecycle`: `Machine[S, A]`; a refused move answers 409 `invalid_transition` with `state` and `allowed_actions` (`AbortRefusal`); `TestStatesReferenceIsCurrent` keeps `docs/reference/states.md` rendered.
- `proposals`: the one writer of `proposals` and `proposal_revisions`, moved only through `ProposalMachine`; `Merge` saves through `dashboards.Service.Save`.
  `awaits` (`requester` or `editors`) decides whose inbox an open proposal is in (`inbox_reason`); access to merge or discard never reads it.
- `grantmode`: the `direct` or `propose` mode of a connected agent's grant, set by `internal/server/mcp`, read with `grantmode.From`.
- `presence`: `Of` is the one rule for `working`, `listening` and `offline`.
- `agentsview`: `GET /agents`, read only; `run_usage->>'cost_usd'` is the only cost source and an unpriced run counts in `unpriced_runs`, never as zero.
- `search`: one ranked full-text query with visibility joined in the same statement; no service writes for search.
  `Existing` is the one read behind `find_existing`: candidates by an OR of the ask's words and an overlap with `query_terms`, visibility first, then `Ask.Grade` (pure) decides `same`, `related` or none; `same` needs a data panel, which an observation has through its panel blocks, and a datasource type that never meets caps the grade at `related`.
- `modelproviders`: the one writer of `model_providers` and `model_provider_lists`, an Admin's extra model providers per workspace and the model list fetched for each provider (and for the environment one, under the key `environment`); the lists are fetched only through the `modellists` queue and the harness, never by the server; the `SLASHOBSERVE_LLM_*` provider is never stored and stays every workspace's default.
  A key is sealed with `sealed.PurposeModelProviderKey` and opened only by `ProviderSettings` at claim and by `requestOf` in `lists.go` for a list request; no response, log line or audit entry carries it, and `TestAProviderKeyNeverLeavesTheServer` greps for it.
  A base URL is checked at save and again at claim; there is no dial-time or DNS-rebinding guard, because the harness dials the provider itself.
  `Provision` keeps the rows with `provisioned` true in step with the model providers file at each start, in the workspace's own transaction: it never touches a row added in the app, refuses a uid or label such a row holds or two entries share, checks each base URL as `Create` does, parks the label of a row it renames so labels may swap or chain, applies a dropped model even while something names it (one warning at start counts the saved agents and triggers), and reseals a key only at start; `Update` and `Delete` answer 409 `provisioned` for its rows (`TestAProvisionedKeyNeverLeavesTheServer`).
- `webhooks`: the one writer of `webhooks` and `webhook_deliveries`; `Worker` delivers from a per-webhook `(cursor_xid, cursor_seq)` through `activity.Store.Next` as the owner, so nothing is written in a change's transaction.
  A webhook request goes through `egress.Client.Send`; never log or store its URL, headers, body or the response, only status, error code and duration.
- `grafanaconn`: imports are `grafana_syncs` rows moved only by `SyncMachine`, held by a 60 s lease renewed every 10 s; a second lease expiry fails the import.
- `mcpauth`: the OAuth 2.1 server for MCP clients and `Authenticate`, the only reader of OAuth access tokens; `auth` never imports it.
  `oauth_grant_live(g)` is the one SQL rule of a live grant; only revoke statements test `revoked_at IS NULL` alone.
  A token, code or refresh hash carries no workspace, so `Authenticate`, the code exchange, the refresh and the revoke look it up in each served workspace in turn (`inHoldingWorkspace`) and run in the one that holds it; a hash held only by a workspace the server does not serve is refused like an unknown one.
  On `/w/<slug>/mcp` `Authenticate` looks only in the named workspace (`Served.ToSearch`), so a token of another workspace is refused with 401; an access token's workspace goes on `Access.Workspace`, and `/mcp` then runs in it.
  A resource is the bare `<public URL>/mcp` or a workspace's `<public URL>/w/<slug>/mcp` (`resourceSlug`, shape only; `/oauth/authorize` looks the slug up only in single mode, refusing a workspace it does not serve with `invalid_target`, because in multi mode the unauthenticated answer must not reveal whether a slug exists), and a grant is matched by the workspace its row lives in, never by the slug text in its resource, so a grant made on bare `/mcp` in single mode keeps working in multi mode and a slug rename disconnects no agent.
  `oauth_requests` is install-level, because a request exists before its workspace is chosen: `GET` and `deny` on `/oauth/requests/:id` take the `signed_in` floor and answer anywhere, while `approve` keeps the Viewer floor and makes the code in the path's workspace, answering 409 `wrong_workspace` when the request's resource names another workspace.
  A connection request is bound to the browser that started it: `/oauth/authorize` sets the `so_connect` cookie (`browserBinding`, reused while the browser holds one), the request stores only its SHA-256, and the consent routes answer any other browser 403 `browser_mismatch` and neither show nor consume it.
- `stars`: starred dashboards; keys get 403 `user_session_required`.
- `public`: public links, `EffectiveSelections` and the stored RCA view, which never touches the live observation.
  Creating, listing and revoking a link needs Manage on the folder and `public.Service` decides: a personal folder answers 409 `personal_folder`, a version reading `${__user.*}` 422 `user_scoped`.
- `savedsearches`: the one writer of `saved_searches`; it never runs a query.
- `pins`: the one writer of `evidence_pins`, a person's record that a chat's evidence went into a dashboard version or an observation block they added; `List` returns only pins whose target the reader can view, and keys get 403 (`RequireUser`).
- `specfiles`: the dashboard file layout; `DirName` escapes only `%` and `/`, so any title round-trips.
- `livetext`: the running text of a run, sent on `slashobserve_run_text` and kept in memory per server and workspace; never stored in a table.
- `taste`: layout and field rules for the reference dashboards' test.
- `studio`: saved agents, moved only through `Machine`, and the trigger engine.
  `Wake` is the one function that starts a run for a trigger; `EvaluateTriggers` is the per-minute leader job (`scheduler.PerWorkspace`) that polls event triggers through `activity.Store.Next` as the owner, checks at most 200 rule triggers a workspace and fires schedules.
  A rule's state (`ok`, `pending`, `firing`, `no_data`, `error`) is kept on its trigger, and `no_data` and `error` never wake an agent.
  `TriggersStartPaused` makes a new trigger start `paused` whenever the model provider is not `replay`, so a real provider never runs from a trigger until a person turns it on.
- `signals`: the chat's scope and start page reads under `/signals`, deterministic and model-free; it reads only `Visible` datasources and answers a failing source in `unavailable` with a fixed message, never the error's text; `as_of` (Admins only) pins every read through `datasource.WithNow`, and rollouts feed only the suggestions.
  `Series` and `CheckSeries` are the one read of a rule trigger (see `queryproxy/CLAUDE.md`).
  `Changed` runs only queries it builds itself (no caller text), under `readLimits` with one upstream slot per query, and keeps each datasource's reading 5 minutes per window; `Rank` and its floors are the one rule for what counts as a move.
  `Suggest` is the one builder of suggested questions, from template text with only names, times and titles filled in; a revise names only a dashboard the caller can comment on.
- `surface`: tests only: the `/observe` guide checks and the API-to-MCP-and-CLI parity.
- `workspace`: the workspace a request, run or job runs in, and the `workspace_id` log attribute (`LogHandler`).
  A workspace's base is `/w/<slug>`; `server.workspacePaths` (inside `compressReads`) strips it, maps a slug the server does not serve to `workspace.Nowhere()` (an id no row has), and marks the context `workspace.Named`.
  The server's first gin middleware (`inWorkspace`) is the only place a request gets its workspace: the named one, else the first workspace in single mode, else in multi mode a `sok_` key's own workspace (`auth.KeyWorkspace`) or `Nowhere`.
  The exceptions are a public link at the root, whose workspace `public.Handler.InLinkWorkspace` finds by looking its token up in each served workspace, a run or OAuth token on bare `/mcp`, and the built-in agent's claims, which walk the served workspaces (`internal/claims/CLAUDE.md`); under a base the token lookups search only the named workspace (`Served.ToSearch`); `app` puts the workspace on the context every loop and job derives from.
  Every address the server builds for a person or agent goes through `links.Base` (`For` absolute, `Path` relative, `Under` another root such as the built-in agent's loopback address), which adds the context workspace's base only in multi mode; a `Location` header stays root-relative, because `workspacePaths` adds the base to it.
  An operation marked `x-scope: install` in the API description, and all of `/api/v1/auth/*`, answers 404 under a base (`TestEveryWorkspaceOperationDocumentsNotFound` makes every other operation document that 404).
  The first workspace has the fixed id `workspace.DefaultID` (`workspace.Default()`), so a `workspace_id` column can default to it without rewriting rows; boot runs in it until the server has loaded its workspace.
  In-memory state that holds data of a workspace (slots, limits, caches, registries) lives in a `workspace.Keyed` or a map keyed by the context's workspace, never one shared value; a context without a workspace gets its own empty bucket.
  A background loop over workspace data (the datasource sync, the webhook worker) runs once for each served workspace, in that workspace's context, and what bounds a loop (the worker's delivery slots) is counted for each workspace, so a slow workspace never delays another.
  A scheduler job that touches workspace data is registered through `scheduler.PerWorkspace(served, fn)`, which runs `fn` once in each served workspace's context under the job's one lease and metric, giving each a share of what is left of the lease deadline and starting from a different workspace each run; only a job over install-level tables (`audit_partitions`, the heartbeat, the audit export with its one `audit_export_cursor` row) and an edition's jobs stay on the boot context.

## Import boundaries

- `revisions` never imports `dashboards`, `findings`, `observations` or `threads`; it takes them through interfaces and `ObserveOptions` funcs adapted in `internal/app/app.go`.
- `threads` and `search` never import `findings`.
- `auth` never imports `mcpauth`, and `public` never imports `queryproxy/proxyhttp`.

## Secrets and configuration

- Never log secret values, the database URL, the OIDC client secret or the LLM API key, and never echo them in an error.
- The datasources file never holds a secret: reference one by an `*Env` name starting `SLASHOBSERVE_` or a `*File` path.
- `SLASHOBSERVE_SERVICE_ACCOUNTS_FILE` is the only credential made with no person in the loop: keys come from `keyFile`, never inline, and are stored only as SHA-256.
  `auth.EnsureProvisioned` (decision in `planProvision`) never adopts an account it did not create, and the API answers 409 `provisioned` to role changes and revocation on those accounts.
- Use `SLASHOBSERVE_OIDC_ISSUER_URL` exactly as given (issuer comparison is exact); `SLASHOBSERVE_OIDC_INTERNAL_URL` only rewrites the back-channel host.
- The CLI sends its saved key only to the server and workspace it was saved for, and its person token only to the server it was saved for; `observe login` saving another server drops the other one.
- The CLI calls a workspace's operations under its base (`client.base`) and the `x-scope: install` ones at the root (`client.install()`), and a person token only ever at the root.
- `observe skill install` writes only the skill embedded in the CLI, never one fetched from a server.

## HTTP, MCP and auth

- Register every `/api/v1` route except `/auth/*` and `/public/*` through `auth.Routes` with its lowest role (`auth.RequireRole`); handlers never check roles.
- Feature packages register through `Register(api auth.Routes)` and never see a raw gin group, except `server.PublicRegistrar`.
- Only `public.Handler` and `proxyhttp.PublicData` register on `/api/v1/public` (no session, `Cache-Control: no-store`, the path token as the only credential). A middleware (`public.Handler.InLinkWorkspace`, passed as `server.Options.PublicWorkspace`) first puts the link's workspace on the request, found by the token's hash in each workspace the server serves, or only in the named one under a base.
- Under a workspace's base, a person without a membership there gets 404 `not_found` from `require`, after the CSRF check, the same body as for an unknown slug, recorded as the install-level `auth.workspace_refused`; `RequestPrincipal` applies the same rule and also ends a stream once the workspace is no longer served.
- A person's role is their `workspace_members` row in the workspace of the request, and a person without one has no role there: `auth.RoleSignedIn` is the floor for `/me`, `/me/workspaces` and `/instance`, any other floor refuses them, and `GetUserPrincipal` finds no principal for them (webhook workers, Studio triggers, queued revisions and MCP stop).
  Sign-in writes the user, a pending invite and the membership in one transaction (`registerUser`), and every role write goes through `auth.Service.writeRole`.
- `auth.RequireUser` is a separate principal-kind check after the role, so a key cannot manage keys whatever its role.
- Sessions, CLI person tokens and sign-in codes, keys, public link tokens and OAuth codes and tokens are made by `opaquetoken.New` and stored only as SHA-256.
- Cookie-authenticated mutations pass `http.CrossOriginProtection`.
- Origin, actor and label are display only; access always reads `auth.Principal`.
- Request OIDC `groups` only when discovery lists it in `scopes_supported`.
- `/mcp` sits outside `/api/v1` (`server.Options.Mounts`), so the contract check does not cover it; its auth rules are in `server/CLAUDE.md`.
- OAuth access tokens are accepted only on `/mcp`.
- A CLI person token (`sop_`, from `observe login --browser`) is a `sessions` row of kind `cli`, resolved only in `auth.Service.require`.
  It is accepted only as a Bearer on `/api/v1` and only on the `RoleInstallAdmin` and `RoleSignedIn` floors: `RequireRole` answers any other floor 403 `person_token_scope` and records `auth.scope_rejected`.
  It is never accepted as a cookie, on `/mcp`, or through `BearerPrincipal` or `RequestPrincipal`, and a browser session is never accepted as a Bearer.
- Only a person signs the observe CLI in, in their own signed-in browser; no agent, MCP tool or key starts, allows or cancels a CLI sign-in or lists a person's CLI sessions.
  `/auth/cli/authorize` and the `/auth/cli/requests` routes take only a browser cookie session and answer 401 to any `Authorization` header, and a request is bound to the person and the browser that started it (the `so_cli_login` cookie).

## Access

- `folders.LevelFor` is the one rule for what a caller may do with a dashboard, for web, API, MCP, CLI and runs.
- `datasourceadmin` (`access.go`) is the one writer of `datasource_access_requests`: only a signed-in person asks (`auth.RequireUser`), one open request per person and datasource, and only an Admin grants or declines.
  A datasource has no per-person access, so a grant goes through `Service.Update` to the `everyone` audience, and every audience change from `admins` to `everyone` grants the datasource's open requests in its transaction (`settleAccessRequests`).
- A dashboard or folder the caller cannot see answers 404 `not_found`, the same as an unknown id; a visible one with too low a level answers 403 `forbidden_role` with `forbidden.RoleMessage` (`TestAHiddenDashboardAnswersTheSame404AsAnUnknownOne`).
  `ErrNoAccess` maps to that 404 in every handler.
- Every HTTP route keyed by a dashboard id declares `RequireDashboard`.
- List queries filter by `Levels.Visible()` and fail closed; every count covers only folders the caller can see; services check writes themselves.
- Streams re-read the caller's principal and levels at every ping (`RequestPrincipal`).
- A run is checked at enqueue and again at claim, after reloading the requester.
- Inserts that lose a race with a delete map `db.IsForeignKeyViolation` to 404.
- Deleting a dashboard is permanent and cascades; the `delete_dashboard_findings` trigger ordering is in `dashboards/CLAUDE.md`.

## Database

- Migrations are new goose files `internal/db/migrations/NNNNN_snake_case.sql` after `00001_baseline.sql`; never edit a merged migration.
- Versions are immutable and linear; the conditional `latest_version` update is the concurrency check (409 `version_conflict`).
- A change sends one notification inside its transaction, and `events.Notify` is the only sender on `events.Channel`.
- Event payloads carry ids and capped names, never comment text, to stay under the 8000-byte `pg_notify` limit (`TestCommentEventStaysUnderNotifyLimit`).
- Every payload on `slashobserve_events`, `slashobserve_agent_requests` and `slashobserve_run_text` names its `workspace`; a listener admits it through `workspace.Served.Admit`, which drops a workspace this server does not serve and reads a payload without one, from a server before workspaces, as the default workspace's.
- The pool may sit behind PgBouncer in transaction mode: `LISTEN`, the migrator and session advisory locks use `SLASHOBSERVE_DATABASE_DIRECT_URL` (`db.DB.direct`), and `NOTIFY` stays on the pooled transaction.
- `DB.WithSessionLock` serializes boot provisioning across servers.
- Every pooled statement runs as the database's app role (`slashobserve_app_<database>`) in the workspace of its context, under row-level security on tables in a workspace, and a context without one is refused (`db/CLAUDE.md`).
- Never add a cost column: a run's cost is `cost_usd` inside `run_usage`, computed once by `runsession`.

## Logging

- Use `log/slog`; request logs record the path, never the query string, and pass it through `loggedPath`, which hides public tokens (`TestLoggedPathHidesPublicTokens`).
- Never log secrets, prompt text, query text, variable values, tool results, MCP client names, OAuth codes, tokens, `state`, redirect URIs or registered client names.
- The `asset fetch failed` and `action run` lines never hold URLs, paths, queries, bodies or action inputs.
- A failure is a fixed message plus `logattrs.Failure(code, err, ids...)`, never `err.Error()`; a panic is logged by its type only.
- `sloglint` forbids the keys `error` and `err`; review keys built through a variable or helper by hand.
- A fatal startup error keeps its text only through `described` in `internal/app/app.go`; never echo a URL setting.
- Pass an error through `clientgone.Handle` before logging at ERROR or answering 500.
- `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS` is the one exception that lets the harness log a scrubbed provider message.

## API contract

- Document every `/api/v1` route, every status a handler can return, and every query parameter in `api/`.
- Keep `additionalProperties: false` on response objects.
- `SLASHOBSERVE_API_CONTRACT_CHECK=true` runs only in the e2e stack, never in production.
- A list route answers 400 `invalid_request` for an unknown parameter or a refused value (`internal/server/queryparams.go`), so a new parameter must be added to the route's YAML.
- `/api/v1` answers `Cache-Control: no-store`; a safe, large read may opt into `httpapi.RevalidatedJSON`, never for query proxy data.
- Wire format: `snake_case` fields (the Spec keeps camelCase), RFC 3339 UTC times, errors as `{"error","code"}` plus named fields, `WWW-Authenticate: Bearer` on 401, opaque `cursor` and `next_cursor` (null at the end) with `limit`.

## Tests

- Integration tests use real Postgres, Prometheus and ClickHouse through testcontainers, never mocks.
- `spec/examples/time/resolve-cases.json` keeps the Go and TS relative time resolution in step.
- `dbtest.Main` in `TestMain` and `dbtest.New(t)` give each test its own migrated database; they skip under `-short`.
