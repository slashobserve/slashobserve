# Backend conventions

Rules for `internal/` and `cmd/`; those for `pkg/` are in the root `CLAUDE.md`, which lists the guides next to packages and loads for any file.
Packages with their own guide are left out below, and so are those whose name says what they do.

## Packages

- `workspacesettings`: the one writer of `workspace_settings`, except the reserved `model_list.environment` row (`IsReservedKey`) that `modelproviders` owns, and the reader of a workspace's settings (`For(ctx)`) and limits (`limit.*` rows, capped by `WorkspaceSettings.Capped`); `MayChangeLimits` is the one place that decides who may change a limit.
- `actor`: who made a write; `Label`, `LongLabel` and `ClientName` are the only place an actor or an MCP client name becomes display text, and text a model reads or a person sees without the web tooltip takes `LongLabel`, which keeps who an agent acted for.
- `llm/pricing`: the one model price table; a model without a complete price is never priced as zero.
- `ratelimit`: in-process fixed-window limits, counted and timed apart for each workspace (`Window`, at most 10000 keys), `Gate` (a caller's own limit before the total, so one caller never spends the total) and `ClientKey` (an IPv6 address counts by its /64).
  A total that divides a process and fleet cap, and the sign-in, key-miss and CLI token limits, are `NewShared`: one count for every workspace.
  An unauthenticated endpoint keys its limit on the client address resolved through `SLASHOBSERVE_TRUSTED_PROXIES`: gin's `ClientIP`, or the audit scope's `IP` behind a `server.Options.Mounts` handler.
- `fleet`: each server's heartbeat (times from Postgres only) and `Share(total)`, the one rule for dividing a fleet-wide total among live servers.
- `tctest`: every testcontainer start in tests goes through its ryuk retry.
- `egress`: the only fetcher of user-supplied URLs; never fetch one with your own `http.Client`.
  `egress/allowlist/` holds the outbound domain table and the `SLASHOBSERVE_OUTBOUND_DOMAINS` lock.
  `Client.PrivateCallTripper` allows `http` and private addresses, and only an MCP source provisioned with `allowPrivate` or an A2A agent whose Admin set `allow_private` reaches it.
  `egress.MetadataOrLinkLocal` is the one list of link-local and cloud metadata addresses; every dialer refuses it, `datasource.NewDialer` included.
- `a2a`: the only A2A client, behind its own `Agent`, `Task` and `Event` types; a card is fetched through `egress.Client.FetchAuthorized` and calls go through `CallTripper`, or `PrivateCallTripper` only for an agent that allows private addresses; gRPC interfaces are refused; `a2atest` is the scripted fake agent for tests; `a2a/serve` is the only A2A server, our own `a2asrv.RequestHandler` over a `Tasks` port (a message with `taskId` is `Continue`, SSE is `Subscribe`), with no database, runs or auth; a `Tasks` implementation honours ctx in `Subscribe`, redacts secrets in `GetPush` and `ListPush` for anyone but the creator, and refuses with `serve.Invalid`, `Forbidden` or `Unsupported`, whose public text is all a caller sees, while any other error is logged by type only.
- `sealed`: the only place a stored secret is sealed or opened, with one HKDF purpose per kind and the owning row's id as additional data; a `Key` is the install key (`SLASHOBSERVE_SECRET_KEY`), a `DataKey` a workspace's.
- `drafthttp`: `POST /datasources/{uid}/draft-query`, the HTTP face of `tools.Registry.DraftQuery`; drafts are synchronous, stored nowhere, capped in process and by `draftbudget`, which counts per workspace under the bare principal key.
- `drafts` and `modellists`: in-memory queues whose turns and provider model lists the harness answers (`claim_draft`, `claim_model_list`); the server never calls a provider, and with no listening harness a draft answers `agent_unavailable` and a list `listing.ErrUnavailable`.
- `tailhttp`: the SSE live tail; one poller per stream, 5 per person, no query slot.
- `lifecycle`: `Machine[S, A]`; a refused move answers 409 `invalid_transition` with `state` and `allowed_actions` (`AbortRefusal`); `TestStatesReferenceIsCurrent` keeps `docs/reference/states.md` rendered.
- `proposals`: the one writer of `proposals` and `proposal_revisions`, moved only through `ProposalMachine`; `Merge` saves through `dashboards.Service.Save`.
  `awaits` (`requester` or `editors`) decides whose inbox an open proposal is in (`inbox_reason`); access to merge or discard never reads it.
- `agentsview`: `GET /agents`, `GET /agents/connected` and `GET /agents/service-accounts` (the last two on the one paging contract), read only; `GET /agents` with `purpose` (and an optional `subject`, read with `ChatSubjectViewable`) lists only what `Handler.Choice` allows, and `MayChoose` is the same rule as a check: Observer while the module is on, saved agents only for `private_responder`, while the module is on and the agent is `active`, service accounts never for `comment_agent`, A2A agents only to an Admin while the agent is `active` or `paused_admin` (what `studio.MayRunA2A` allows), and for `private_responder` only the kinds the workspace settings `private_chat_connected_agents`, `private_chat_service_accounts` and `private_chat_a2a_agents` leave on; `runs.usage->>'cost_usd'` is the only cost source and an unpriced run counts in `unpriced_runs`, never as zero.
- `search`: one ranked full-text query with visibility joined in the same statement; no service writes for search.
  `Existing` is the one read behind `find_existing`: candidates by an OR of the ask's words and an overlap with `query_terms`, visibility first, then the pure `Ask.Grade` decides `same`, `related` or none; `same` needs a data panel, which an observation has through its panel blocks, and a datasource type that never meets caps the grade at `related`.
- `webhooks`: the one writer of `webhooks` and `webhook_deliveries`; `Worker` delivers from a per-webhook `(cursor_xid, cursor_seq)` through `activity.Store.Next` as the owner, so nothing is written in a change's transaction.
  A request goes through `egress.Client.Send`; never log or store its URL, headers, body or the response, only status, error code and duration.
- `grafanaconn`: the one writer of the `datasources` rows of kind `import` (type `grafana`, uid `grafana-<id without dashes>`, `config.url`, the token in `secrets` sealed under `sealed.DatasourcePurpose(datasource.KindImport)`, the last test in `checked_at`, `check_ok`, `check_message` and `check_failure_kind`); imports are `grafana_syncs` rows moved only by `SyncMachine`, held by a 60 s lease renewed every 10 s; a second lease expiry fails the import.
- `datasourceadmin` (`access.go`): the one writer of `access_requests` rows of `target_kind` `datasource`; only a signed-in person asks (`auth.RequireUser`), one open request per person and datasource, and only an Admin grants or declines.
  A datasource has no per-person access, so a grant goes through `Service.Update` to the `everyone` audience, and every audience change from `admins` to `everyone` grants the datasource's open requests in its transaction (`settleAccessRequests`).
- `stars`: starred dashboards; keys get 403 `user_session_required`.
- `pins`: the one writer of the `placement` rows of `run_outputs` (`ref_kind` dashboard or observation; `body.pin_id` is the pin's stable id), a person's record that a chat's evidence went into a dashboard version or an observation block they added; `List` returns only pins whose target the reader can view, and keys get 403 (`RequireUser`).
- `schemacheck`: the one read of the upgrade's checks, `schema_problems()` (the SQL the last migration of the v0.1.8 backfill runs and stops on) plus the datasource secrets `secretkeys.UnreadableDatasourceSecrets` cannot open; `schema_notes()` counts what the upgrade left out on purpose (a `notes` list that never fails the check), `GET /workspace/schema-check` (Admin) is the `observe doctor` `schema` row, and the server runs the secret check at start and refuses to serve when one fails.
- `savedsearches`: the one writer of `saved_searches`; it never runs a query.
- `objects`: the one registry of object kinds, each described by the package that owns it (`Objects()`) and registered in `internal/app/app.go`; a card is read with the same access check as the object's own route, answers `ErrNotFound` alike for a hidden, unknown or malformed id, and is cut to the caller's budget by the registry.
  `objects.Titles` is the one rule for titles in folders only Admins can read, used by the list tools and by cards.

## Import boundaries

`TestPackagesKeepTheirImportBoundaries` (in `internal/surface`, which has tests only) holds these:

- `revisions` never imports `dashboards`, `answers`, `observations` or `conversations`; it takes them through interfaces and `ObserveOptions` funcs adapted in `internal/app/app.go`.
- `conversations` and `search` never import `answers`; `auth` never imports `mcpauth`; `public` never imports `queryproxy/proxyhttp`.
- `a2aproject/a2a-go` is imported only under `internal/a2a`, which never imports `runs`, `conversations` or `revisions`.
- `mark3labs/mcp-go` is a server only in `internal/server/mcp`, `internal/mcpauth` (the protected-resource metadata) and `tools/codeserver`, and a client only in `internal/inboundmcp`.

## HTTP and access

- Register every `/api/v1` route except `/auth/*` and `/public/*` through `auth.Routes` with its lowest role (`auth.RequireRole`); handlers never check roles.
- Feature packages register through `Register(api auth.Routes)` and never see a raw gin group, except `server.PublicRegistrar`.
- `/mcp` sits outside `/api/v1` (`server.Options.Mounts`), so the contract check does not cover it; its auth rules are in `server/CLAUDE.md`.
- Origin, actor and label are display only; access always reads `auth.Principal`.
- `folders.LevelFor` is the one rule for what a caller may do with a dashboard, for web, API, MCP, CLI and runs.
- A dashboard or folder the caller cannot see answers 404 `not_found`, the same as an unknown id; a visible one with too low a level answers 403 `forbidden_role` with `forbidden.RoleMessage` (`TestAHiddenDashboardAnswersTheSame404AsAnUnknownOne`).
  `ErrNoAccess` maps to that 404 in every handler.
- Every HTTP route keyed by a dashboard id declares `RequireDashboard`.
- List queries filter by `Levels.Visible()` and fail closed; every count covers only folders the caller can see; services check writes themselves.
- Streams re-read the caller's principal and levels at every ping (`RequestPrincipal`), and a run is checked at enqueue and again at claim, after reloading the requester.
- Inserts that lose a race with a delete map `db.IsForeignKeyViolation` to 404.

## Events and versions

- Versions are immutable and linear; the conditional `latest_version` update is the concurrency check (409 `version_conflict`).
- A change sends one notification inside its transaction, and `events.Notify` is the only sender on `events.Channel`; payloads carry ids and capped names, never comment text, to stay under the 8000-byte `pg_notify` limit (`TestCommentEventStaysUnderNotifyLimit`).
- Every payload on `slashobserve_events`, `slashobserve_agent_requests` and `slashobserve_run_text` names its `workspace`; a listener admits it through `workspace.Served.Admit`, which drops a workspace this server does not serve and reads a payload without one, from a server before workspaces, as the default workspace's.
- A run's cost is `cost_usd` inside `runs.usage`, computed once by `runsession`; never add a cost column.

## Secrets and logging

- The datasources file never holds a secret: reference one by an `*Env` name starting `SLASHOBSERVE_` or a `*File` path.
- Use `log/slog`; request logs record the path, never the query string, and pass it through `loggedPath`, which hides public tokens (`TestLoggedPathHidesPublicTokens`).
- Never log, or echo in an error, a secret value, the database URL, the OIDC client secret, the LLM API key, prompt text, query text, variable values, tool results, MCP client names, OAuth codes, tokens, `state`, redirect URIs or registered client names.
- The `asset fetch failed` and `action run` lines never hold URLs, paths, queries, bodies or action inputs.
- A failure is a fixed message plus `logattrs.Failure(code, err, ids...)`, never `err.Error()`; a panic is logged by its type only.
- `sloglint` forbids the keys `error` and `err`; review keys built through a variable or helper by hand.
- Pass an error through `clientgone.Handle` before logging at ERROR or answering 500.
- `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS` is the one exception that lets the harness log a scrubbed provider message.

## API contract

- Document every `/api/v1` route, every status a handler can return, and every query parameter in `api/`; keep `additionalProperties: false` on response objects.
- `SLASHOBSERVE_API_CONTRACT_CHECK=true` runs only in the e2e stack, never in production.
- A list endpoint that feeds a table takes `httpapi.PageParams` (`limit`, `offset`, `cursor`) and returns `httpapi.Page` (`next_cursor`, `total_count`), counted with the same filter as the page.
  A list with no keyset order takes `httpapi.OffsetPageParams` and answers `window.Page(total)`, whose `cursor` only carries the next offset; `internal/auth`, which `httpapi` imports, parses through `internal/paging`, where the parameters and the page shape live.
- A list route answers 400 `invalid_request` for an unknown parameter or a refused value (`internal/server/queryparams.go`), so a new parameter must be added to the route's YAML.
- `/api/v1` answers `Cache-Control: no-store`; a safe, large read may opt into `httpapi.RevalidatedJSON`, never for query proxy data.
- Wire format: `snake_case` fields (the Spec keeps camelCase), RFC 3339 UTC times, errors as `{"error","code"}` plus named fields, `WWW-Authenticate: Bearer` on 401, opaque `cursor` and `next_cursor` (null at the end) with `limit`.

## Tests

- `spec/examples/time/resolve-cases.json` keeps the Go and TS relative time resolution in step.
- Integration tests use real Postgres, Prometheus and ClickHouse through testcontainers, never mocks: `dbtest.Main` in `TestMain` and `dbtest.New(t)` give each test its own migrated database, and skip under `-short`.
