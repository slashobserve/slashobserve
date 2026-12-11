# Agent tools and prompts

`internal/agent` has no code of its own.
`agent/tools` is the only place agent tools are defined, `agent/brief` builds `get_run_brief`'s brief, `agent/route` holds the investigation task types, `agent/prompts` the prompts, and `agent/prompts/skill` the `/observe` skill (a leaf package so the CLI embeds it without the Spec).

## Registry

- A tool file registers its entries with `registerEntries` in its own `init` and keeps its `name`, `desc`, `prop` and `schema` constants in that file; `schemas.go` holds only the names and `prop*` constants several files share.
- Wording that differs between MCP and the agent is a `variants` entry in `wording.go` that names its tools and fills a `{placeholder}` in their description or schema; an MCP save that sends a build-only field (`finish`, `planned_panels`) is refused as an unknown field (`TestDashboardSavesAreRefusedWithTheirReasons`).
- `TestSurfacesDifferOnlyByNamedVariants` fails on any other difference, on a placeholder no tool uses, and on a description of 2000 bytes or more, in every run shape.
- A new tool left out of runs updates `leftOutOfRuns` (`runtools.go`, with its reason), `TestToolsLeftOutOfRuns` and the counts in `docs/concepts/agent.md` (`TestAgentDocsStateTheToolCountsOfTheRegistry`); `TestRunsOfferEveryToolNotLeftOut` fails on a tool neither offered in a run nor left out.
- `docs/use/mcp.md` has one row per tool with its lowest role.
- `renamedTools` keeps a v0.1.7 name answering until v0.1.9; a row's `in` turns the old name's arguments into the current tool's (`reply_to_comment`'s `comment_id` becomes `post_message`'s `thread_id`) and its `out` turns the current result into the old name's v0.1.7 shape (`save_finding` answers `finding_id` where `save_answer` answers `answer_id`, both the run id).
- A tool that can overwrite or discard saved work is listed in `destructiveTools` (`hints.go`, `TestEveryToolHintFollowsWhatItDoes`).
- A rule that lives only in a schema description belongs in the authoring guide, because `prompts.Schema()` strips annotations.
- A renamed tool is a row of `renamedTools` (`renamed.go`): `Registry.call` resolves the old name first, so every check, allowlist and run offer sees only the current name, `Registry.Renamed` lists the aliases for `/mcp` with a deprecation sentence, and `List()`, the counts and the roles table never hold one; `docs/use/mcp.md` and `docs/reference/api-behavior.md` have the old-name table (`TestTheDocsListEveryOldNameWithItsReplacement`), and `testdata/v0.1.7-tool-names.txt` lists every v0.1.7 tool, each of which must still answer (`TestEveryToolNameOfV017StillAnswers`).

## Offering

- `Tool.OfferedIn` keeps `MCPOnly` tools out of every run; reads go in every mode, writes and `Answers` tools in every mode but suggest, and investigate never gets the Spec writers.
- `contextReads` (`list_mcp_sources`, `find_mcp_tools`, `call_mcp_tool`) are offered only in investigate runs and chat questions (`Run.Chat`), pinned by `TestToolsOfferedInInvestigationsAndChatQuestionsOnly`.
- `Tool.OfferedInRun` is `OfferedInMode` narrowed by `Tool.InTask` (`tasktools.go`) and `Tool.OnAllowlist` (`agentscope.go`), so a task type or an allowlist only narrows (`TestATaskTypeNeverWidensWhatItsModeOffers`).
  The MCP transports are built from `OfferedInMode`, and `listableRunTools` (`internal/server/mcp`) drops what the task or allowlist leaves out, so the built-in and a connected agent list the same tools.
- A mode-offered tool outside the task type answers `unknown_tool` with the type's tool names.
- The harness classifies an investigation and sends the type once as `report_run`'s `task`; a connected agent's run is never narrowed.
- `list_more_tools` sets `Result.AllTools`, kept as `State.AllTools` for the rest of the run.
- `TestEachTaskTypeOffersItsOwnTools` pins `spec/examples/agent/route/task-tools.json` (`-update` rewrites it), which the harness checks its narrowing and every tool a playbook names against.
- A saved agent's run (`Run.SavedAgent`) calls only `Run.Tools` and `alwaysAllowed` (`save_answer`, `note_hypotheses`, `list_more_tools`, `react`, `unreact`, `whats_changed`), else `tool_not_allowed`; `CheckAllowlist` and `AllowableTools` judge a list against its owner's role, `PersonOnly` and open MCP sources.
  Its `Run.Folders` narrow what it reads through `withFolderScope`, never widen it.
  `agentscope_ext_test.go` holds all three.
- `RunFor` (`runfor.go`) maps a run's `intent` to the agent's mode.

## Roles and write scope

- A tool's `MinRole` is the lowest role the web app needs for the same work: Viewer for every tool except `save_answer` (Editor) and the audit reads and `run_dashboard_health` (Admin); `TestToolRoles` enforces it.
- `MinRole` is checked on every call, inside runs too except for `Answers` tools; the run transports hide tools above the requester's role.
- Every offered write names its target in `writeTargets`, and `writeScopeViolation` refuses with `out_of_scope` a write outside the run's subject, its own creations, its committed build and its own chat's runs, or with an empty target id.
- `personStateWrites` are offered only in a chat run, and a private ask writes nothing else; `Run.privateAsk` covers a private investigation (`Run.PrivateInvestigation`), which writes nothing shared either.
- A run that read Admin-only data creates, renames or moves nothing into a folder others read: `placement.RunWrite` and the folder writes read the run from the actor or `actor.RunIn` and answer `ErrRestrictedAnswer`.
- A comment write inside a run is refused with `invalid_request` (`rejectAgentRun`); comment tools ask an agent only with `to: agent`, through `conversations.Asks`.
- An agent or MCP block write passes the same evidence checks as a finding's panels (`checkPanel`), and a snapshot or RCA never carries query text (`splitQueries` in `internal/observations`).
- `internal/agent/tools/importonly.go` rejects the import-only edits named in the root guide.
- A run's datasource scope (`Run.Datasources`) is checked only in `datasourceScopeRefusal` (`runscope.go`), reached from `Registry.instance` and `listNames`, and answers `out_of_scope_datasource`; `list_datasources`, `list_services` and `brief.Structured` list only the scope.
  It narrows what the requester can read and never widens it; `Run.Services` only reaches the brief.

## Builds

- A create run (`Run.Mode` create) must have called `find_existing` before `create_dashboard` or `create_observation`, unless its request chose `build_new`: `existingCheckRefusal` (`find_existing.go`) refuses with `check_existing_first` from `createRunAllowed` and the run branch of `create_observation`, reading `Run.ExistingChecked` from the run state.
  The check that ran lifts it, not what it found; revise and investigate runs, imports and MCP calls outside a run are never held to it.
- `finish`, `planned_panels` and `row` exist only in the agent's schemas (the `build` variant), and the agent's `update_panels` takes one `upsert` item.
- A build save adds or changes at most one non-row panel (`onePanelPerSave`).
- The server owns every build position: body `x` and `y` are ignored, an unchanged panel keeps its `gridPos`, and `place` (`place.go`) places new, resized or re-rowed panels through a panel patch.
- `chooseSize` (`sizes.go`) fills only a size the model left out; a sent size is never changed.
- `import_grafana_dashboard` is a direct first save and is refused in a run that already has a build.

## Run-only fields

- In a built-in run (`tools.Run.BuiltIn`) `save_answer` stores `unverified`, `reads_refused`, `unchecked` and each cause's `signals`, `score`, `band` and `queries` (`findingagent.go`); a connected agent's are ignored.
- `checked` is worded per surface (`{checked_prop}`): the harness replaces the built-in agent's with the datasources its data reads returned from, and a connected agent lists its own; `not_checked` is the same on both, and the built-in agent's unfinished reads are added to it unless their datasource is in `checked`.
- `save_answer` takes `claims` in every run on both surfaces; only each claim's `figures` is worded per surface (`{claim_figures_prop}`), because the harness fills the built-in agent's from the facts the claim cites.
- `note_hypotheses` (`ledger.go`) is registered only when the investigation loop is on (`TestTheLedgerToolIsRegisteredOnlyWhenTheLoopIsOn`).
- `read_series` (`readseries.go`) is investigate-only: at most 50 series within 120 KiB.
- `brief.Structured` marks a datasource `everyone` through `runsession.Service.everyoneReads`; those are the sources of the preflight sweep.
- `brief.request.zone` comes from the server (`zoneAt`), so the server and harness never disagree on a zone label.

## Prompts

- The run text files (`system.md`, `investigate.md`, `playbook/`, `scope.md`, `facts.md`, `ledger.md`, `code.md`) belong to the harness, which imports them at build time; Go embeds the first four, and the guides, only to serve the MCP prompt `observe` (`prompts.Build`, `prompts.Investigate`).
- `harness/test/route.test.ts` checks every tool a playbook names against `task-tools.json`.
