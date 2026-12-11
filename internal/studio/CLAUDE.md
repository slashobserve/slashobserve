# Studio

Saved agents, moved only through `Machine`, and the trigger engine.

- `Wake` is the one function that starts a run for a trigger: it starts a saved agent's run as its owner, through the path of Run now, after the checks of owner access, scope, agent state, budget, cooldown, duplicates and the hop limit of 3 (`TestAWakeFollowsTheBrakesInOrder`).
  An agent inside a run never starts one (`TestToolsLeftOutOfRuns`), and its own writes never wake itself (`TestAnEventCauseDropsSelfTriggersAndCarriesTheHop`).
- A wake that finds the agent paused, Admin-paused, over budget or stopped, and a Run now that finds it paused, over budget or stopped, is refused with that reason (`paused_budget`, `paused_admin`), recorded in the activity log and told to its Tell list, never dropped quietly (`TestARefusedWakeIsRecordedToldAndRateLimited`).
- `EvaluateTriggers` is the per-minute leader job (`scheduler.PerWorkspace`): it polls event triggers through `activity.Store.Next` as the owner, checks at most 200 rule triggers a workspace (`MaxRulesPerWorkspace`) and fires schedules.
- A rule's state (`ok`, `pending`, `firing`, `no_data`, `error`) is kept on its trigger, and `no_data` and `error` never wake an agent (`TestARuleWithNoDataOrAFailingReadNeverWakes`); its reads are `signals.Service.Series` and `CheckSeries`.
- An A2A agent is an `agents` row with `protocol` `a2a`, added from its card by an Admin only (`createA2A`), at most 20 a workspace (`MaxA2AAgents`); its credential is sealed with `sealed.PurposeA2AAgentSecret` and the row's id, and only `A2AAuth` opens it.
  The server moves it to and from `unreachable` (`SetReachable`), and `prepareRun` and `Admit` both refuse its runs with `a2a_runs_not_dispatched` until runs are handed to A2A agents.
  A refetched card that sends a kept credential to another host (`a2a.Card.CredentialHosts`) is refused with `a2a_secret_needed` (`sameCredentialHosts`); no MCP tool changes, pauses or resumes an A2A agent or adds or changes its triggers (`refuseA2A` in `internal/agent/tools`).
  `updateA2A` fetches the card before taking the row lock and merges the patch again onto the locked row, fetching once more only when the card URL, `allow_private` or auth kind it needs differs (`cardFor`); each change is a version (`recordVersion`) whose `Definition.A2A` shows `secret_set`, never the secret.
- `TriggersStartPaused` makes a new trigger start `paused` whenever the model provider is not `replay`, so a real provider never runs from a trigger until a person turns it on (`TestARealProviderRefusesATriggerCreatedActiveAndSaysWhoTurnsItOn`).
