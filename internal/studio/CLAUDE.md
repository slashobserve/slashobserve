# Studio

Saved agents, moved only through `Machine`, and the trigger engine.

- With the built-in agent off for the workspace (`Config.BuiltIn`), `Wake` and Run now refuse with `builtin_agent_off` before any other check, and `EvaluateTriggers` wakes nothing but moves event cursors and schedule due times past the time spent off, so nothing is replayed when it comes back on.
  Saved agents read as `paused_admin` with `state_reason` `builtin_agent_off` while it is off; the stored state is never written (`TestSavedAgentsReadAsAdminPausedWithTheirReasonWhileTheBuiltInAgentIsOffAndRunNowIsRefused`, `TestTheTriggerJobSkipsAWorkspaceWithTheBuiltInAgentOffAndReplaysNothingWhenItIsBackOn`).
- `Wake` is the one function that starts a run for a trigger: it starts a saved agent's run as its owner, through the path of Run now, after the checks of owner access, scope, agent state, budget, cooldown, duplicates and the hop limit of 3 (`TestAWakeFollowsTheBrakesInOrder`).
  An agent inside a run never starts one (`TestToolsLeftOutOfRuns`), and its own writes never wake itself (`TestAnEventCauseDropsSelfTriggersAndCarriesTheHop`).
- A wake that finds the agent paused, Admin-paused, over budget or stopped, and a Run now that finds it paused, over budget or stopped, is refused with that reason (`paused_budget`, `paused_admin`), recorded in the activity log and told to its Tell list, never dropped quietly (`TestARefusedWakeIsRecordedToldAndRateLimited`).
- `EvaluateTriggers` is the per-minute leader job (`scheduler.PerWorkspace`): it polls event triggers through `activity.Store.Next` as the owner, checks at most 200 rule triggers a workspace (`MaxRulesPerWorkspace`) and fires schedules.
- A rule's state (`ok`, `pending`, `firing`, `no_data`, `error`) is kept on its trigger, and `no_data` and `error` never wake an agent (`TestARuleWithNoDataOrAFailingReadNeverWakes`); its reads are `signals.Service.Series` and `CheckSeries`.
- `TriggersStartPaused` makes a new trigger start `paused` whenever the model provider is not `replay`, so a real provider never runs from a trigger until a person turns it on (`TestARealProviderRefusesATriggerCreatedActiveAndSaysWhoTurnsItOn`).
