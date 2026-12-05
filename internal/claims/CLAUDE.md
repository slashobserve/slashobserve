# Claims

The claim, report and offer side of agent runs.

- `BuiltIn()` is the server's own sidecar; `eligible` accepts it only with this server's instance id.
- Only an offer to the built-in claimer carries `model` (provider key included) and `agent` (`agentSettingsOf` in `internal/app/agentruntime.go`); no log line, error or other offer may carry a `ModelSettings`.
  Its `model.model` and `model.effort` are the run's own (`revisions.Request.Model` and `Effort`, resolved at admit from the catalogue), and every other setting stays the server's.
- The server applies none of the run loop settings itself; they reach the harness only through that offer.
- `ReleaseHeld` requeues the built-in claimer's running runs when its child exits.
- `Release` (`release_run`) is fenced by claimer, attempt and the claim epoch when sent.
  It deletes the run's tokens before the release, because the delete is by run and would take the next holder's token afterwards.
- `claims.CleanText` is the one cleaner of agent-supplied text.
- `claim_run` long polls skip the global MCP slot because `claims` caps them.
  A wake reaches only the polls of its workspace (one hub each), but `maxWaiters` counts every workspace's waiting polls together, because it bounds this process's goroutines; `maxWaitersPerClaimer` is per hub.
- The run time limit is config's decision; `claims` has no default of its own.
