# Configuration

`config.Load` is the only reader of `SLASHOBSERVE_*` variables; `config.EditionLookup` hands an edition only the `SLASHOBSERVE_EE_*` ones.

## Process and workspace settings

- A setting is a process setting (read once by `Load`, kept in `Config`) or a workspace setting (`WorkspaceSettings`, one row per workspace in `workspace_settings`, read through `workspacesettings.Store.For(ctx)`); `workspaceSettingTable` in `workspace.go` is the one list of workspace settings, and a stored value is validated by the same parser as the variable.
- A workspace setting given in the environment is seeded into the default workspace at every start with source `environment`: it wins over a stored row, and removing the variable deletes the row so the setting returns to its default.
  A later workspace reads its stored row or the built-in default, never the first workspace's environment value, so servers sharing a database must share the same environment values.
- A reader of a workspace setting takes `For(ctx)` once for each request, claim or attempt, not on each model or tool call: `claims` at the offer and each report, `runsession` when an attempt's session is created (the limit is kept in its state), `revisions` at admit; a process-wide cap stays a process setting.
- `requirePricedModel` (`internal/app/app.go`) reads only the environment's cost limits at start, so a limit stored later is not checked against the price table.

## Runs and models

- The run loop settings (`SLASHOBSERVE_AGENT_INVESTIGATION_*`, `SLASHOBSERVE_AGENT_FINDING_GROUNDING`, `SLASHOBSERVE_AGENT_SESSION_RENEW_KIB`, `SLASHOBSERVE_AGENT_CODE_MODE`) reach the harness only as `agent` in the built-in claimer's offer (`agentSettingsOf`); the model call cap, a workspace setting, is put on that offer by `claims` for the run's workspace.
- The session renew default lives only in the harness (`defaultSessionRenewBytes`); add no Go default.
- A run has no time limit and no model-call cap unless set, and unset reaches the harness as `max_model_calls` 0.
- A cost limit and an unpriced model, the default or any in `SLASHOBSERVE_LLM_MODELS`, stop the server at start.
- `LLM.Models` is the typed list that is always offered, `SLASHOBSERVE_LLM_MODEL` first and always in it; the catalogue adds the models the harness fetched from the provider, minus the ones an Admin hid, and is empty only when no provider or no model is set.
- `config.LLMEfforts(provider)` is the one list of efforts a provider takes; `internal/app` builds the catalogue (`internal/llm/catalogue`) from `LLM` and it, so the settings stay the only source of what the environment's provider offers; an Admin's providers (`internal/modelproviders`) add to that list per workspace and never replace it.
- `LLM.QuestionEffort` applies only to runs that `revisions.Request.Investigates`: the set value, else `DefaultQuestionEffort` on Anthropic only.
- `SLASHOBSERVE_AGENT_WORKERS` sets the pool floor (`TestPoolFloorGrowsWithTheWorkers`).
- `SLASHOBSERVE_PROVISION_DIR/<slug>/` holds the `datasources.yaml`, `service-accounts.yaml`, `mcp-sources.yaml` and `model-providers.yaml` of a served workspace other than the first (`LoadWorkspaceFiles`); the first workspace reads only its top-level files and settings, and `specfiles.WorkspaceDir` is the one check that a slug stays inside the directory.
- `SLASHOBSERVE_MODEL_PROVIDERS_FILE` (`model-providers.yaml` in a workspace folder) is read once by `Load` or `LoadWorkspaceFiles`; a key comes only from `secretEnv` or `secretFile` and a bad file stops the server at start (`TestModelProvidersFile`).
