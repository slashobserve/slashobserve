# Run session

Every call of a run token session, and a claimer's `report_run`, `finish_run` and `get_run_brief`, go through `runsession`.
It holds the run's lifecycle (build, settle, usage, the single `Finish`) and none of the agent's guards; the harness owns guards, grounding, the sweep and routing.
The one guard it keeps is the run's reaction limit: `admit` reserves one of `tools.MaxRunReactions` slots in `State.Reactions` under the session lock before a `react` runs, so parallel or batched calls cannot pass it, refuses the next with `reaction_limit` without dispatching it, and `settle` gives the slot back when the call failed or changed nothing; a later attempt starts from the last attempt's count, and a reaction never sets `Wrote`.
The one thing it keeps for a refusal is the state a tool reads: `State.ExistingChecked` and `State.Existing`, set by a successful `find_existing`, which `Scope` hands to `tools.Run` so the tools refuse a create (`check_existing_first`) before the check; the refusal is the tool's and shows as a step with its code.

- State lives in `runs.session` with the attempt it belongs to (`session->'attempt'`), so a restart or another replica resumes it; a later attempt replaces it.
  An attempt that ends keeps its last state, marked `ended`, for `continuedFrom`, and `open` answers it as not running.
- A session transaction writes the run row only in its last statement (`store`, and `create` writes nothing): every other write to that row (`End`, steps, a commit marker) runs in its own transaction while the session one is open, and would wait on the row lock forever.
- `with` takes the per-run in-process lock (`runLocks`) before an `inFlight` slot, so a busy run waits without holding a slot or a pool connection (`TestARunWaitsForItsLockOrGivesUpWithItsContext`); the session advisory lock (`LockRunSession`) stays the guard across replicas.
- `with` releases the lock and the slot before it records steps, except the steps of a call that ends the run: steps are written only to a running run, so `finish` writes them before `End`.
- `with` runs no datasource query inside its transaction: a call that needs a rebase rolls back with `errRebaseOutside`, `RebaseBuild` runs between transactions, and the call runs again with its result, at most `maxRebases` times before it treats the build as one that cannot rebase.
  So everything a session call does before it asks for a rebase must be safe to run twice.
  A rebase that ends in `dashboards.ErrBuildChanged` is one that cannot rebase: the call discards the build and restarts from the latest version (`TestAReviseBriefRebasesTheBuildOrRestartsOnTheLatestVersionOnce`).
- `dashboards.ErrBuildLost` is a lease loss: drop the attempt's work and write nothing more.
- `State.classifySave` (`outcome.go`) is the one decision of how a save settles the run.
- `Hints` (`_meta["slashobserve.com/call"]`) are honored only for a run assigned to the built-in agent (`internal/server/mcp/run.go`).
- `Input` is the one reader of a run's input (`inputOf`): `claim_run` carries it and `get_run_brief` returns it, and each keeps what it saw in `State.Seen`, so the later read wins and the bookmark moves only when the run ends.
- `agent_state` from `report_run` is stored as `State.Agent` and returned only by `get_run_brief`, never logged or read by a route.
- The first session of an investigation that continues or resumes another, or of a chat question that resumes one and has no build, is seeded by `continuedFrom` (`prior.go`) with that run's last agent state, marked `continued`, and its ledger; `keptAgentState` drops the mark at the next report, so the harness extends the budget once.
- `NoteUsage` runs under its own `usageNoteTimeout`, below the harness's report timeout; when it expires the report still renews the lease.
- The cost is computed once here from the configured model and `llm/pricing`; `overCostLimit` on each usage report, against the workspace's limit read once when the attempt's session is created and kept in its state (a session stored without one reads it once on its next usage report; a stored 0 means no limit), ends the attempt as `budget_exhausted` with its build kept.
- `store` writes the run's usage as it stands, cost included, into the session state as `live`; it is the only source of a running run's `usage` and of its share of the daily spend (`BuiltinSpendSince`).
- A failed call's step keeps the tool's refusal `code` only when it reads as a code (`refusalCode`), so clients never match the message text.
