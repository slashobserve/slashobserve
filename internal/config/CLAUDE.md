# Configuration

`config.Load` is the only reader of `SLASHOBSERVE_*` variables; `config.EditionLookup` hands an edition only the `SLASHOBSERVE_EE_*` ones.

## Runs and models

- The run loop settings (`SLASHOBSERVE_AGENT_INVESTIGATION_*`, `SLASHOBSERVE_AGENT_FINDING_GROUNDING`, `SLASHOBSERVE_AGENT_SESSION_RENEW_KIB`, `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS`, `SLASHOBSERVE_AGENT_CODE_MODE`) reach the harness only as `agent` in the built-in claimer's offer (`agentSettingsOf`).
- The session renew default lives only in the harness (`defaultSessionRenewBytes`); add no Go default.
- `SLASHOBSERVE_AGENT_FINDING_GROUNDING` accepts `off` or `enforce`; `report` is refused at start-up.
- `SLASHOBSERVE_AGENT_RUN_TIMEOUT` defaults to no limit and a set value is at least `1m`; a run has no model-call cap unless `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS` (20 to 2000) is set, and unset reaches the harness as `max_model_calls` 0.
- `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD` and `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD` are spend limits; the server refuses to start with either limit and an unpriced model, the default or any in `SLASHOBSERVE_LLM_MODELS` (`requirePricedModel`).
- `LLM.Models` is the list people may pick a run's model from, `SLASHOBSERVE_LLM_MODEL` first and always in it; empty only when no provider or no model is set.
- `config.LLMEfforts(provider)` is the one list of efforts a provider takes; `cmd/slashobserve-server` builds the catalogue (`internal/llm/catalogue`) from `LLM` and it, so the settings stay the only source of what a run may pick.
- `SLASHOBSERVE_AGENT_WORKERS` (default 8, 1 to 64) sets the pool floor (`TestPoolFloorGrowsWithTheWorkers`).
- `SLASHOBSERVE_LLM_EFFORT` is validated per provider and reaches an OpenAI-compatible provider only when set.
- `LLM.QuestionEffort` applies only to runs that `revisions.Request.Investigates`: the set value, else `high` on Anthropic only (`defaultQuestionEffort`).
- `SLASHOBSERVE_LLM_REQUEST_TIMEOUT` and `SLASHOBSERVE_LLM_IDLE_TIMEOUT` accept `0` for no limit.
