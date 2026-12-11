# Claims

The claim, report and offer side of agent runs.

- `BuiltIn()` is the server's own sidecar; `eligible` accepts it only with this server's instance id (`TestOnlyThisServersBuiltInAndARunTakingAccountMayClaim`).
  Its token reaches only bare `/mcp`, which names no workspace, so it claims across every served workspace (`claimsIn`, starting one further each call so no workspace starves), and `claimedRun` finds a held run's workspace, so a report, release or run tool acts in the run's own workspace (`TestTheBuiltInAgentClaimsARunOfEveryServedWorkspaceAndActsInItsWorkspace`).
  `claimedRun` looks first in the workspace the run was claimed in (`runPlaces`, kept in memory) and otherwise walks the served workspaces in their fixed order; it never moves the claim rotation.
  A workspace whose claim or lookup fails is logged and skipped: a claim fails only when every workspace failed, and a lookup that found nothing returns the failure rather than `ErrNotYourRun`, since the run may be in the failing workspace (`TestAWalkSkipsAFailingWorkspaceAndFailsOnlyWhenEveryOneFails`).
- Only an offer to the built-in claimer carries `model` (provider key included) and `agent` (`agentSettingsOf` in `internal/app/agentruntime.go`); no log line, error or other offer may carry a `ModelSettings` (`TestOnlyTheBuiltInOfferCarriesTheModelAndAgentSettings`).
  Its `model.model` and `model.effort` are the run's own (`revisions.Request.Model` and `Effort`, resolved at admit from the catalogue), and every other setting stays the server's; the model call cap comes from the run's workspace.
  A run that names `<provider uid>/<model>` gets that provider's kind, base URL and key from `Config.Providers` (`internal/modelproviders`) at claim time, so the key is read for that one offer only; a `*UnavailableError` (provider removed, key unreadable, address no longer allowed) ends the run as `provider_error` with its plain reason, and any other lookup error releases the run.
- `Take` is the A2A dispatcher's claim: only an `a2a` claimer whose agent is not `unreachable` takes one (a paused or stopped agent's run is then refused at admit with its reason, as for any saved agent), with a run token on the public `/mcp` like any outside agent that acts with the lower of the requester's role and the agent's `role` (viewer when unset; `actingAs` in `accessOf`, the one place a run token's access is computed, `TestARunTokenOfAnA2AAgentActsWithTheLowerOfItsRoleAndTheRequesters`), and `Claim` refuses an `a2a` claimer, so no poll takes an A2A run (`TestOnlyTheDispatcherTakesARunOfAnA2AAgentThatTakesRuns`).
- `ReleaseHeld` requeues the built-in claimer's running runs when its child exits, in every served workspace.
- `Release` (`release_run`) is fenced by claimer, attempt and the claim epoch when sent.
  It deletes the run's tokens before the release, because the delete is by run and would take the next holder's token afterwards (`TestAReleaseHandsTheRunBackAndDropsItsToken`).
- `claims.CleanText` is the one cleaner of agent-supplied text.
- `claim_run` long polls skip the global MCP slot because `claims` caps them.
  A wake reaches only the polls of its workspace (one hub each), and the built-in claimer's polls, which wait on one hub every wake reaches; but `maxWaiters` counts every workspace's waiting polls together, because it bounds this process's goroutines, and `maxWaitersPerClaimer` is per hub (`TestAWakeReachesOnlyThePollersOfItsWorkspace`, `TestTheCapOnWaitingPollsCountsEveryWorkspaceTogether`).
- The server applies no run loop setting itself, and the run time limit is config's decision; `claims` has no default of its own.
