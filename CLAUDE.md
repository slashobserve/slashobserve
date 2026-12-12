# SlashObserve

SlashObserve is an open-source observability workspace on Prometheus, ClickHouse, Loki, Tempo, Jaeger, Elasticsearch and OpenSearch, where a team and its agents work questions together and keep what they learn.
`/observe` asks the built-in agent for a verified dashboard or an investigation, outside agents connect over MCP and act as the person who connected them, and every change is a saved version in one activity log.
This is the Community Edition monorepo (Apache-2.0), Go module `github.com/slashobserve/slashobserve`.
Every convention is in this file and the area guides.

## Commands

| Command | What it does |
| --- | --- |
| `make build` | Web app, then `bin/` server (UI embedded), `observe` and harness; `server`, `cli`, `harness` build one. |
| `make test` | Go (`-race`), web, harness, benchmark (`uv`) and script tests; parts `test-go` (`GO_TEST_PKGS`), `test-web`, `test-harness`, `test-scripts`, `test-benchmarks`. |
| `make lint` | Linters, type checks, generated-file drift, docs lint, Helm checks; parts `lint-go`, `lint-web`, `lint-harness`, `lint-deploy`. |
| `make ci` | `lint`, `test`, `tidy-check`, `build`: the CI `check` job; `make audit` runs `govulncheck` and `bun audit`. |
| `make generate` | sqlc, `docs/reference/states.md`, web Spec and API types, after editing migrations, queries, the schema, `api/` or a state machine. |
| `make golden` | Rewrite the `pkg/grafana` goldens and `optionmap.json`; `make mutate` runs mutation testing (gremlins) for `MUTATE_PKGS`, not in CI. |
| `make demo` | Astronomy Shop demo on :8080; `demo-build` uses this checkout, `demo-search` adds Elasticsearch and OpenSearch, `demo-code` the shop's source as an MCP source; also `demo-check`, `demo-fault`, `demo-down`, `demo-reset`. |
| `make e2e` | API suite on the `slashobserve-e2e` stack (:18080); also `e2e-browser`, `e2e-all`, `e2e-warm`, `e2e-up`, `scripts/e2e.sh down`. |
| `make replicas-up` | Two-server stack on :48080; also `replicas-down`, `replicas-check` and `loadtest`, never in CI. |
| `make helm-kind` | Chart install, checks, upgrade and rollback on a local kind cluster; `helm-kind-down` deletes it. |

From `web/`: `bun run dev` (Vite on :5173, proxying to :8080), `typecheck`, `lint`, `format`, `test`.
Details: `docs/contributing/testing.md` (suites, stacks, load test, CI), `docs/operate/demo.md`, `docs/operate/kubernetes.md`.

## Area guides

Claude Code loads a subdirectory `CLAUDE.md` only when it reads a file there.
Names without a path are `internal/<name>/CLAUDE.md`.

- `internal/CLAUDE.md`: backend conventions for `internal/` and `cmd/`.
- Runs: `agent` (tools, run offering, prompts), `revisions` (queue, leases, cancel, retry), `transcript` (what a run receives), `a2a` (A2A in and out), `claims`, `runsession`, `studio` (saved agents, triggers), `signals`, `harness` (the supervisor).
- Content: `dashboards` (versions, builds), `folders`, `observations`, `answers`, `conversations` (chats, threads, posting), `activity`, `health`, `public` (public links).
- Data: `db`, `objects` (cards and the restricted-title rule), `queryproxy` (the nine query paths), `datasource`, `inboundmcp` (MCP sources), `modelproviders`, `secretkeys`.
- Server: `app` (assembly and the agent module's switch), `server`, `config`, `workspace`, `auth`, `mcpauth`, `cli`.
- `web/CLAUDE.md` for the frontend, with `web/src/dashboards`, `web/src/panels` and `web/src/components/data-grid`; `harness/CLAUDE.md` for the built-in agent's process; `e2e/CLAUDE.md` for both e2e suites, to read before editing `scripts/e2e.sh`, demo data under `deploy/compose/` or a spec in `web/e2e`.

## Layout

- `cmd/`: the server (a thin main over `internal/app`; its `healthcheck` subcommand backs the Docker health check) and the `observe` CLI, whose client is `internal/cli/`.
- `internal/studio/` is Studio: saved agents and the trigger engine.
- `pkg/spec/`: ObserveSpec types, `Parse`, `Diff`, query macros; `pkg/grafana/`: the importer, its corpus and conformance catalogs; `pkg/extension/`: the edition contract; each has a guide.
- `spec/`: the schema, `defaults.json` and `examples/` (with `invalid/` fixtures), shared by Go, TS and e2e tests.
- `api/`: OpenAPI for `/api/v1`; a feature adds `paths/<feature>.yaml` and one `$ref` in `openapi.yaml`.
- `deploy/`: `compose/` (stores, Dex and server every stack extends), `astronomy/` (the demo), `helm/` (the chart, holding the one internals dashboard, and `kind/`).
- `loadtest/`: standard library only (`TestOnlyTheStandardLibraryIsImported`); `target.go` refuses the demo stack.
- `tools/<tool>/go.mod`: pinned dev tools; `tools/codeserver/` is the demo's read-only MCP server, in the root module.
- `scripts/`: stack lifecycles, release scripts, and `redact.sh`, the one filter keeping secrets out of e2e and replicas failure output.

## Conventions

- `spec/schema/observespec.v0.json` is the Spec source of truth; never edit it without Ishan's sign-off.
- `spec/schema/defaults.json` is read by Go and (generated) by the web: an absent value means its default, the importer drops values equal to it, and renderers read it.
- Never hand-edit generated files (`internal/db/dbsqlc`, web Spec types and validator, `web/src/api/schema*.gen.ts`); CI fails when `make generate` changes one.
- Prefer deep modules, accept dependencies instead of creating them, and add a seam only when two adapters exist.
- Write no docstrings or comments unless they state a constraint the code cannot show.
- Compose services go in `deploy/compose/compose.yaml` with no `build:` (that is `compose.build.yaml`); publish a port only if a browser or developer needs it, on 127.0.0.1 with a `${...}` override.
- `tools/codeserver` serves nothing outside its root (`TestEscapesAreRefused`, `TestSymlinksInsideTheRoot`).
- `benchmarks/` holds Harbor adapters for external benchmarks (`benchmarks/README.md`); its tests are pure logic (no Docker, Kubernetes, network or model), and it copies nothing from the AGPL-3.0 o11y-bench or any benchmark's prompts, problems or rubrics.

## Workspaces

- Every new table carries `workspace_id`, its foreign key to `workspaces` and a row-level security policy, or goes on `Shared` in `internal/db/dbtest/isolation.go` with a reason; a table off `Shared` also needs a seed in `internal/db/dbtest/seeds.go`; `TestEveryTableIsInAWorkspaceOrListed` and `TestEveryTableKeepsAWorkspaceToItsOwnRows` fail otherwise.
- The database is reached only through the scoped path (`Queries()`, `InTx` and the rest of `internal/db`), which runs each statement as the app role in the workspace of its context and refuses a context without one (`ErrNoWorkspace`); only `internal/db` opens a connection (`TestOnlyTheDatabasePackageReachesAConnection`).
  Details are in `internal/db/CLAUDE.md`; how a request, run or job gets its workspace is in `internal/workspace/CLAUDE.md`.

## Dependencies

- Pin exact versions released at least 14 days earlier; `web/bunfig.toml` and `harness/bunfig.toml` enforce it for npm.
- Keep `ignore ./web` and `ignore ./harness` in `go.mod`, so `./...` skips Go files inside `node_modules`.
- Dev tools run as `go tool -modfile=tools/<tool>/go.mod <tool>` and bump with `go get -modfile=... -tool <pkg>@<version>`; never `go mod tidy` a tool modfile.
- Model clients (`ai`, `@ai-sdk/anthropic`, `@ai-sdk/openai-compatible`) live only in the harness, which may also list a provider's models over its local channel (`GET /v1/models`, never a generation); the server makes no model call and keeps only `internal/llm/pricing`.
  The harness retries model calls only in `harness/src/session/mechanics/retry.ts` (SDK `maxRetries: 0`), keeps provider history append-only except `compact` (`Pruner` trims only what is sent), and returns reasoning parts as sent (`withoutReasoning` strips only older kept turns).
- Pin GitHub Actions to a commit SHA with the version in a comment, and Docker images by tag and digest.
- `TestPinnedVersionsMoveTogether` fails when one of these drifts: the Go version (`go.mod`, both Dockerfiles), Bun (`packageManager` in `web/` and `harness/`, `@types/bun`, `oven/bun`), and each store image (Postgres, Prometheus, ClickHouse, Loki, Tempo, Elasticsearch, OpenSearch) across compose, `deploy/helm/kind`, the integration tests and `benchmarks/slashobserve_bench/server.py`.
  Jaeger's compose pin moves alone; its tests stay on the oldest supported release.
- Justify every new dependency in its PR.

## Open core

- Anything Enterprise extends goes behind an interface in `pkg/extension`; core never imports `ee/` (depguard in `.golangci.yaml`, `no-restricted-imports` in the web and harness ESLint configs).
- The public repository never contains `ee/`; the `changes` job in `ci.yml` fails when it does.
- A seam has an open-source default and a test adapter in upstream CI.
- A core change the fork needs lands upstream first; `scripts/fork-drift.sh` fails in the fork when a file outside `ee/` and `.github/workflows/ee-*` differs from upstream (`docs/contributing/open-core.md`).
- `razorpay/slashdocs` is a reference: never import it or copy whole files, and credit verbatim snippets in `NOTICE` (MIT).

## Product rules

- The agent outputs only ObserveSpec JSON or, in an investigation or chat question, a tool-saved finding; its text is never stored or returned.
  Only tool-saved Specs (in suggest mode one validated panel) leave a run; other writes go through registry tools and `runsession`, inside the write scope, as steps.
  The one exception is the hypothesis ledger, stored only with `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP` on and shown only to the requester and Admins.
  `live_text` stays in server memory and is shown as plain text; no path takes LLM-written HTML or JS into the UI.
- `save_answer` ends a run with an answer: an investigation that names an observation writes into it, and a question's or a private investigation's (`kind` `investigate` from a chat with no `observation_id`) stays on the run until the requester saves it (`save_run_answer`).
- A saved finding takes its text, evidence, placement and access from its observation (`/o/<id>`), so it has no folder.
  A chat-only answer (NULL `observation_id`, `/c/<run id>`) is read only by its requester and Admins, on a dashboard only while they can view it, appears in no list, and never creates an observation.
  A Home request to change a dashboard ends in a finding, never a mode change, with `ask_on_dashboard_id`, which `findings.Save` checks the saver can view and returns as `ask_on` only to readers who can.
- The agent saves into a build one panel per save, and only the finished build leaves it, once: a new dashboard's as its first version, a revise's as a proposal that becomes one version only when merged.
  A build is visible only to its requester and, read only, to an Admin; for a revision only while the reader can view the dashboard.
- Text panels render `markdown`, `html` or `code`; HTML is sanitized by one schema (`web/src/panels/text/html.tsx`), variables are escaped for the mode, and links and images allow only http(s), mailto and same-origin.
- The agent and MCP never create or edit a placeholder panel, write HTML into a text panel, or change `actions` (`internal/agent/tools/importonly.go`).
- Imports are the one tolerant first save, recording failing queries in `version.unverified`; later saves keep a failing item only while the parent lists it unverified and it is unchanged.
  `update_panels` and the panel patch route check only changed items, unless the default `time` changes.
  The agent never deletes an unverified panel unless asked.
- `imports.original` (the Grafana JSON) is never returned by the API or shown to the agent.
- Every agent query is time-bounded and limited (series, rows, points, timeout) on the server.
- Panel data runs only queries from a saved Spec, except nine paths: draft preview, build read, explore, finding evidence, public link, trace logs, proposal preview, `show_panel` and the Studio rule triggers' reads; each is described in `internal/queryproxy/CLAUDE.md`.
- Only five routes register on `/api/v1/public` (dashboard view, panel data, variable values, RCA view, RCA frames); an RCA link serves one stored revision and runs no query.
- Whoever has Manage on the folder creates, lists and revokes its public links: a signed-in person, a service-account key, or a connected MCP client acting for its person; an agent in a run never does.
- Only an Admin pauses or resumes every saved agent at once, signed in or with an Admin service-account key; no agent, MCP tool or trigger does.
- No agent, MCP tool or key approves or disconnects an MCP client, manages a Grafana connection, or asks for or decides read access to a datasource; those are people's decisions.
- Only an Admin manages webhooks, signed in or with an Admin service-account key; no agent or MCP tool reads or changes one.
- Only an Admin rotates a workspace's secret key, signed in or with an Admin service-account key; no agent or MCP tool reads or changes one.
- Only an Admin adds, changes or removes a workspace's model providers, signed in or with an Admin service-account key; no agent or MCP tool reads or changes a provider's address or key.
- Workspace settings and limits are an Admin's decision, signed in or with an Admin service-account key; no agent or MCP tool reads or changes them.
- Only an install Admin, signed in in the browser or with `observe login --browser`, creates, renames, suspends, resumes or deletes a workspace, adds, changes or removes its members, grants install Admin, or reads the install's own audit trail; no agent, MCP tool or key does.
- Only a person signs the observe CLI in, in their own signed-in browser; no agent, MCP tool or key starts, allows or cancels a CLI sign-in or lists a person's CLI sessions.
- Only an Admin adds, changes or removes an A2A agent, signed in or with an Admin service-account key; no agent or MCP tool adds, changes or removes one.
- MCP sources are an Admin's decision: no agent or tool registers, changes, discovers, deletes or approves them, and discovery approves nothing; their tool approval is in `internal/inboundmcp/CLAUDE.md`.
- Tools are defined once in `internal/agent/tools`; MCP and agent wording differ only by the named variants in `wording.go`.
  The one exception is the built-in agent's own `run_code` (Code Mode), a harness-only wrapper over a run's reads with no server tool behind it; see `harness/CLAUDE.md`.
- A suggest run writes nothing, an investigation writes no Spec, and `get_spec_guide` returns only the JSON Schema in a run.
- No agent inside a run starts, retries, re-runs, continues, concludes or cancels a run or sets its chat's scope (`TestToolsLeftOutOfRuns` keeps these tools out of runs); runs start from a person in the web app, their service-account key (the `observe` CLI) or an MCP client acting for them, and from the Studio trigger engine, which starts a saved agent's run as its owner through `studio.Wake` and refuses a paused, over-budget or stopped agent and says why (`internal/studio/CLAUDE.md`).
- A run token (`sot_`) session acts as the requester, lists only tools its mode and role reach, records a step per call and passes every call through `internal/runsession`, which has no guards: a connected agent brings its own.
- No MCP tool deletes anything; a tool that can overwrite or discard saved work is advertised destructive (`TestEveryToolHintFollowsWhatItDoes`).
- `internal/agent/prompts/skill/observe/SKILL.md` is the one `/observe` guide, also the MCP prompt `observe`; `internal/surface` fails when it names a missing tool or command.
- Every `/api/v1` operation lists its MCP tools and `observe` commands in `x-surfaces`, or a reason quoting an existing rule (else `notBuilt`) in `internal/surface/exceptions_test.go` (`TestEveryOperationReachesMCPAndTheCLI`).
- The authoring guide is `internal/agent/prompts/spec_guide.md` plus `guide/<type>.md` per datasource type; only `prompts.GuideFor` picks sections.

## Workflow

- Make atomic commits that build and pass alone; messages describe the change only, with no task numbers or co-author trailers.
- A user-visible change updates its `docs/` page in the same commit; pages have `title` and `description` front matter, no `#` heading, and relative `.md` links.
- Add no e2e check unless the owner asks for one; unit-test pure logic; fixing a failing check is allowed.
- Coverage floors (`scripts/coverage-floors.tsv`, `coverage.thresholds` in `web/vitest.config.ts`, `harness/bunfig.toml`) only go up, a package at 100% keeps a floor of 100, and a new Go package adds its tests and its floor.
- Never commit ADRs, decision records, the brief or implementation plans; decisions live in the `CLAUDE.md` files.
- Create repositories, push and open PRs only after Ishan says go.
- `main` merges only through the merge queue; the required `check` job waits for every job that ran.
- Markdown: one sentence per line, never an em dash.
