# Server assembly

`Run(ctx, extension.Set)` assembles and serves the server; `cmd/slashobserve-server` only dispatches the subcommands and hands over the build version.

- An edition's jobs register before the scheduler starts and its loops stop together with the server; a failing `Configure` or `Start` is logged by code only, never its text.
- A job, mount path or readiness name the server already uses, or a route it already serves, stops startup as `extension_invalid` (`newHandler`).
- A fatal startup error keeps its text only through `described` in `app.go`; never echo a URL setting.
- `app.go` adapts the `ObserveOptions` funcs and interfaces `revisions` takes for the packages it must not import.

## The agent module

The agent module is the built-in agent and Agent Studio: `a2adispatch`, `harness`, `modelproviders`, `modellists`, `studio`, `drafts`, `drafthttp` and `draftbudget`.
It is wired only in `internal/app`, so the server runs and serves the core with the agent off (`TestTheServerBootsWithTheBuiltInAgentOffAndServesTheCore`).

### The switch

- Two settings make one capability: the install switch `SLASHOBSERVE_BUILTIN_AGENT` (`on` by default, `off`, anything else stops start-up with `invalid_config`) and the workspace setting `builtin_agent` (`on` by default, changed by Admins only).
  The agent is on in a workspace where both are on (`agentModule.enabled`, read by the rest of the server as `revisions.Service.BuiltIn(ctx)`).
- The capability is read from the settings store on each call, with no cache, so a toggle takes effect on the next request (`TestModuleRoutesAndTheCapabilityFollowTheWorkspaceWhileTheInstallIsOn`).
- With the install switch off the store reads `builtin_agent` as `off` from the environment whatever is stored, and a change answers `409 set_by_environment` (`TestTheInstallSwitchOffLocksTheBuiltInAgentSettingAndOverridesAStoredOn`).
  The server reads no `SLASHOBSERVE_LLM_*` variable, checks no model and starts no harness (`TestTheModuleOffNeitherChecksTheModelNorTurnsTheAgentOn`).
  A model providers file stops start-up (`TestAModelProvidersFileNeedsTheBuiltInAgent`), and a workspace folder's `model-providers.yaml` is skipped with one warning (`TestAWorkspaceModelProvidersFileIsSkippedWithTheBuiltInAgentOff`).
- Turning the workspace setting to a new value is audited as `agent_module.toggle`; setting it to the value it has writes nothing and ends no run (`TestASettingThatDoesNotChangeTheBuiltInAgentIsNotAudited`).
- Turning it off ends the workspace's queued built-in runs in the same transaction (`RefuseQueuedBuiltIn`): a run is failed with `agent_off`, and one whose cancel was already requested ends canceled.
  Running runs finish.
  The switch takes the claim lock before it locks the queued runs and locks them in id order, so it waits for a claim or a sweep instead of racing it (`TestTurningTheBuiltInAgentOffWaitsForTheClaimLockBeforeRefusingQueuedRuns`, `TestTheSwitchAndTheSweepLockQueuedRunsInIdOrder`).
  The built-in claim skips a workspace where the agent is off (`claimsIn`, `TestAWorkspaceThatTurnsTheBuiltInAgentOffRefusesItsQueuedRunsAndTheClaimSkipsIt`).

### What turns off with it

- `module.routes` wraps the draft routes (`POST /datasources/{uid}/draft-query`, `POST /saved-agents/draft`) and every model provider route, and `modelListRoute` wraps only `GET /models` of the observe routes; each answers `404 agent_off` per request and nothing else of the observe routes does (`TestModuleRoutesAnswerAgentOffOnlyWhenTheModuleIsOff`, `TestOnlyTheModelListOfTheObserveRoutesAnswersAgentOff`).
  A route that starts a run answers `503 agent_unavailable` as it does with no model, not `agent_off`.
- The module MCP tools are `moduleTools` in `internal/agent/tools/module.go`.
  Off for a workspace they leave `tools/list` and answer `unknown_tool` there while another workspace keeps them; the call is audited, because the MCP library runs the filter on a one-tool list before each call and `withoutModuleTools` leaves that list alone (`TestAModuleToolIsUnknownInAWorkspaceWhereTheBuiltInAgentIsOffAndKnownWhereItIsOn`, `TestAModuleToolCalledWhileTheBuiltInAgentIsOffAnswersUnknownToolAndIsAudited`).
- Off for the install, the registry is built without the module tools, and the tool wording and the server instructions stop pointing at them (`TestNoWordingPointsAtAModuleToolWhenTheBuiltInAgentIsOff`); the wording and the `saved_agent_triggers` job stay install-wide, so a workspace that is off keeps both.
- `/me` reports `builtin_agent` and `studio` from the workspace's capability.
- The saved agent routes (`studio.NewHandler`) are not wrapped and keep answering, and so do an agent of your own over MCP and every core route.

### Saved agents with the module off

- A saved agent reads as `paused_admin` with `state_reason` `builtin_agent_off` and loses Run now from its actions; nothing is written, so an agent its owner paused stays paused and each agent returns to its own state when the module is back on (`TestSavedAgentsReadAsAdminPausedWithTheirReasonWhileTheBuiltInAgentIsOffAndRunNowIsRefused`).
- `Wake` refuses with `builtin_agent_off` before the hop limit and every other brake, recorded, told and rate limited like any refused wake, and Run now answers `409 builtin_agent_off`.
- The state filter of `GET /saved-agents` and `GET /agents` derives the state in SQL, so a list never shows `paused_admin` and answers `state=active` with the same agent (`TestSavedAgentsReadAsAdminPausedInTheListAndItsStateFilterWhileTheModuleIsOff`).
- The `saved_agent_triggers` job is registered only when the install switch is on (`TestTheTriggerJobIsRegisteredOnlyWhenTheModuleIsOn`).
  It still runs for a workspace that is off, to move event cursors and schedule due times past the time spent off, so nothing is replayed when the agent comes back (`TestTheTriggerJobSkipsAWorkspaceWithTheBuiltInAgentOffAndReplaysNothingWhenItIsBackOn`).

### Runs of A2A agents

- A run is the built-in agent's only when it has no agent, or its agent has no grant, no service account and protocol `mcp`.
  The built-in claim, `LockQueuedBuiltInRuns` (the module-off refusal) and the daily limits all say all three, so an A2A agent's run is never claimed by the built-in agent, refused by the switch or counted against its spend; the sweep expires an unclaimed run of a grant, a service account or an A2A agent (`TestARunAssignedToAnA2AAgentIsNeverTreatedAsABuiltInRun`).
- `assigned_kind` in `run_rows` still reads `builtin` for an A2A run.

### The import guard

- `TestNoCorePackageImportsTheAgentModule` walks `cmd`, `internal` and `pkg` and fails when a package outside the module imports `a2adispatch`, `harness`, `modelproviders`, `modellists`, `studio`, `drafts`, `drafthttp` or `draftbudget`; `agentModulePackages` is the list, and only `internal/app` and, for `studio` alone, `internal/agent/tools` may import them, because every tool is defined there.
- `TestPackagesKeepTheirImportBoundaries` (`internal/surface`) holds the same rule for the six packages without `studio`.
- `internal/llm` (`pricing`, `catalogue`, `listing`) stays core, because token prices, the model catalogue and the cleaning of provider model lists serve agents outside the module and the budgets of every run.
- Every contract row that needs no built-in agent runs with it on and off (`TestEveryContractRowRunsInBothModesUnlessItNeedsTheBuiltInAgent`).
