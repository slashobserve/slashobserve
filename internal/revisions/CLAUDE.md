# Run queue

`revisions` holds agent requests (runs): enqueue, claim, lease, settle, cancel, retry and continue.
It takes builds through its `Builds` interface (`buildStore` in `internal/app/app.go`) and findings, observations and threads through interfaces (`Threads`) and `ObserveOptions` funcs.

## State and claims

- A run's `state` changes only through `RunMachine` moves, and each queue query is fenced by `RunMachine.From(action)`.
- Every claim names a `Claimant` and takes only rows of its assignee under the claim lock.
- `Service.admit` is the one place a claimed run is checked.
- The daily spend limit (`spend.go`) is checked only in `admit`, at a built-in run's first claim (`checksDailySpend`), against `BuiltinSpendSince` from midnight UTC, the cost of finished built-in runs plus each running built-in run's live session cost (`run_sessions.state->'live'`, current attempt); over it the run fails with `daily_spend_limit` and no steps, and a failed sum fails it with `daily_spend_unread`, never lets it through, because a release would skip the check at the next claim.
  The limit is the workspace's own setting (`workspacesettings`, read at the claim), and `BuiltinSpendSince` sums the rows of the context's workspace under row-level security; a limit that cannot be read releases the run to be claimed again, since it cannot be known that a limit exists, while a spend that cannot be read fails it as `daily_spend_unread`.
  The workspace's agent runs a day limit (`limit.agent_runs_per_day`) is checked in the same gate after the spend: `CountBuiltinRunsStartedSince` counts the built-in runs started since midnight UTC, this one included and the ones refused by this gate left out, and a count above the limit fails the run as `daily_run_limit`, and a limit or count that cannot be read fails it as `daily_spend_unread` like the spend, never a release, because the next claim skips the daily checks; two claims racing at the limit can both be refused, never both let through.
- `Service.sweep` runs in the `agent_requests_sweep` job and in a claim's transaction at most once every `ClaimSweepEvery` (5 s) on each server and workspace (`sweepGate`), so claim polls do not each sweep under the fleet-wide claim lock; it expires outside runs unheld for `UnclaimedFor` as `agent_unavailable`.
  The claim query itself skips exhausted, canceling and committed runs, so a skipped sweep only delays settling them; an outside run just past `UnclaimedFor` may still go to its own assignee's claim in that window.
- `queue_position` is computed on read, never stored.
- An observe request has no dashboard until it finishes; look up a saved version by request id only.

## Lease and fences

- A claimer holds a run by a `LeaseTTL` (60 s) lease that each `report_run` renews; a renewal that affects no row drops the attempt's work without finishing or releasing.
- Fence every holder write (lease renewal, steps, build writes, finish, settle, release, run token renewal) on `claim_epoch` in SQL.
- Never fence a holder write on `attempts`, and never lower `claim_epoch`: a release hands the attempt back and the next claim reuses the number under a higher epoch (`run_fence_queries_test.go`).
- The claim tools match `claim_epoch` when sent and the attempt alone otherwise.
- `runsession.Service.open` checks the epoch on every call; after that check only a commit and a finding carry their own fence, the commit marker.

## Saved version wins

- A commit (`CommitBuild` or its proposal path) and a run's `findings.Save` end their transaction with an epoch-fenced marker (`MarkAgentRequestCommitted`, `MarkAgentRequestFindingCommitted`); 0 rows rolls back as `ErrBuildLost` or `findings.ErrRunLost`.
- The version insert takes only `KEY SHARE` on the run row, so terminal queries rely on the marker's row lock to wait.
  They read `coalesce(saved.<x>, r.committed_<x>)` from the re-read locking row, never from a self-join, which sees the old row.
- The marker never sets `dashboard_id`, `result_version` or the state.
- A marked run is final: never claimed or requeued again, and settled as succeeded once its lease expires (`TestACommittedRunIsNeverHandedOutAgainAndSettlesAsSucceeded`).
- `dashboard_versions.agent_request_id` is unique: a request commits at most one version.
- A run proposal counts as saved: the run succeeds with `result_kind = 'proposal'` and no `result_version`, and `proposal_id` with its `proposal_state`, merged version and `proposal_withdrawn` (discarded by its author) is read in `ListAgentRequestBuildState` (its latest proposal by `run_id`), never stored on the run.

## Who may act

- `runAllowed` is the one rule for who may start a run, keyed by `intent` (`ask`, `apply`, `suggest`); `source` is only a label.
  `apply` needs Comment (every revise run commits as a proposal), `suggest` needs Edit, an investigation filing into an observation needs the Editor role, and any other `ask` needs Comment on its subject or the create rule.
- A private ask (a chat `ask` with no `observation_id`, `PrivateAsk`) opens no observation, has no activity owner, and is read only by its requester and Admins; one that is not an investigation skips the investigation caps.
- A private investigation (`kind` `investigate` from `Start` with no `observation_id`) is a private ask that keeps `investigation` true, so the caps, the loop and the structured finding apply; `RunTarget.Private` lets it through with what a private ask needs on its subject, and with only the Viewer role from Home (`runAllowed`).
  Only an investigation that files into an observation (`RunTarget.Files`) needs the Editor role, and `SubmitInvestigate` callers other than `Start` still open one.
- A chat ask that is not an investigation (`AskedPrivately`) reached through its observation is `redacted` for anyone but the requester and Admins, until `ShareRun` shares it into a thread they can read; a failed thread read counts as unreadable.
- A private investigation is shared into a thread like a private ask (`SharedPrivately`, `sharedWith`); its thread readers never get the chat or the ledger (`usageShownTo`).
- Only the requester may cancel or continue: `allowedActions` (`machine.go`) is the one rule, and `requesterRow` answers others 403 (404 for an unseen new-dashboard request).
  Add no way for anyone else to stop a run.
- `keep_build` needs Edit; `POST /dashboards/{id}/suggestions` checks Edit.
- `ReadObserve` (`service.go`) is the one place an Admin reads a request it could not otherwise see, `read_only` with no actions; write and build-save routes use `GetObserve`.
- A dashboard runs one non-suggest request at a time, queuing up to `MaxActive`.

## Scope

- A chat's `scope` is written only by `SetChatScope` and by the request that creates the chat (`takeChat` stores the request's scope).
- `inheritChatScope` is the one place a request takes its chat's scope, part by part for what it does not send; a `revise` takes no window and no `as_of`.
- A run stores what it ran with in `scope`; its `context_from`, `context_to`, `time_zone` and `as_of` columns stay what the run uses, and retry and continue copy all of them (`againScope`).
- A run's `context` column holds the typed references the sender attached (`askcontext.go`); `WithRequestedContext` is the one check, before anything is written.
  It leaves out (`errLeftOut`, counted in `context_dropped`) a reference the requester cannot read, in the same way whether it is hidden or unknown, so nothing leaks; only a malformed reference (kind, shape, bad time, over `MaxContextRefs`) is refused.
  The start path resolves a `time_range` against the request's `as_of` and stores a relative window once in `context_from` and `context_to` when the run has none and is not a revise, so `RequestOf` reads only the columns and the union of datasource and service references with the scope's; the stored `scope` never changes.
  Retry, continue, re-run and a queued turn keep the references and re-check them for the person starting the new run (`againScope`, `queuedStartRequest`), dropping silently what that person cannot read; `QueueTurn` sets the subject from the chat before the check.
  A `person` or `agent` reference is only a pointer with no effect on what the run reads; `Mentionables` (adapted from `threads` in `internal/app/app.go`) resolves them by the `@` picker's rules, a person only when the run's dashboard or observation (`WithContextSubject`) is one they can view, so with no such subject a person is left out rather than refusing the send.
- `build_new` is the requester's choice to build without the existing check: only a request for a new dashboard may send it (400 `invalid_request` otherwise), it is a column and not part of `scope` because a chat never inherits it, and retry, continue and re-run copy it through `againScope`.
- A built-in run records its model in `model` at enqueue (`modelColumn`: the catalogue's default when none was picked) and its `effort` only when one was picked (`effortColumn`, NULL otherwise).
  `admit` puts the default current at claim on a run with no effort (`RunEffort`; `LLM.QuestionEffort` for an investigation), and the run view shows that effort through `effortOf`, or the one in `run_usage` once the run has reported it.
  Only the catalogue (`internal/llm/catalogue`, `WithCatalogue`) refuses a model or effort it does not list (400 `model_not_allowed` or `effort_not_allowed`, `checkChoice`); an effort sent alone is checked against the model the request runs on, and a re-run's against its original run's.
  Retry, continue, resume and re-run copy both through `againScope` (a re-run may change them), so a run with no chosen effort keeps NULL; a queued turn keeps what it was queued with (NULL for the default); `RunModel` and `RunEffort` put a model or effort no longer listed back on the default, at enqueue, at a queued turn's start and at claim.
  The catalogue is a `catalogue.Source` read per workspace (`WithCatalogue`, `CatalogueFor`): `WithRequestedChoice` reads it once and keeps it in the ctx, and `runColumns` (not a read inside the enqueue transaction) takes the model and effort from that copy.
  A record provider's model is stored as `<provider uid>/<model>` and the environment's as the bare name, so stored runs from before providers keep meaning the environment provider.
  `run_usage.effort` is the effort the run was configured with, as the harness reports it; `tuning.forCall` may step a planning call up from it.
- `Rerun` (`rerun.go`) is the requester's new run of a finished chat ask or investigation with another window, `as_of`, time zone, model or effort: `rerunRow` builds the changed row and `resubmit` starts it, so it follows the retry paths.
  `rerun_of` always names the question's first run (`RerunRoot`), retry and continue copy it, and `versions` lists only the runs in the read run's chat.

## Cancel, retry, continue

- Cancel is a state move: a queued run, or a running one with an expired lease, settles `canceled` at once; a live one moves to `canceling` and its worker finishes it.
- The lease renewal returns `cancel_requested_at`, and the first report that sees it answers `canceling` with `stop`.
- Conclude (`POST /observe/{id}/conclude`) only sets `conclude_requested_at` on a running investigation of its requester; the lease renewal returns it and every later report answers `conclude: true`, and the agent, not the server, stops reading and saves the finding.
  On an investigation failed with a code in `moreCallsFailures` it is a continue (`continueInvestigation`) whose successor is inserted with `conclude_requested_at` set and `ConcludeExtraCalls`; `concludable` (`machine.go`) decides both cases.
- The canceled outcome is recorded after the saved-version check (`endingOutcome`), so a version saved first still succeeds the run.
- A run has one successor, held by the unique `agent_requests_successor_key` over `coalesce(retries_id, continues_id)` (`TestARunTakesOneSuccessorWhetherItWasRetriedOrContinued`).
- Retry is open to anyone who can see the run and may start that kind, and the new run is the caller's.
- Continue moves the stopped build with `MoveAgentRequestBuild` in the insert's transaction; the stopped request stays `failed`, so its epoch never moves.
- An investigation has no build: it continues only when it failed with a code in `moreCallsFailures` (with `extra_calls`, 1 to `MaxExtraCalls`, default the maximum) and resumes only with one in `resumeFailures`; both are a successor with `continues_id` filed into the same observation, and `continuable` and `resumable` (`machine.go`) decide, so `allowed_actions` stays the one source of what is offered.
- A chat question with no dashboard and no build to continue (`chatQuestion`) resumes when it failed with a code in `questionFailures` after at least one tool call (`made_calls` from `ListAgentRequestBuildState`); the successor is a `continues_id` run in the same chat through `resubmit`, and a refusal or a forbidden requester only retries.
- The build row keeps Continue and save exclusive: `MoveAgentRequestBuild` needs `build_saved_at IS NULL` and `SaveStoppedBuild` needs its delete to remove exactly one row.
- The continue note passes `CheckContinueNote` and is stored only in `continue_note`.
- Retry and Continue copy the thread message, context and assignee, and refuse 409 `assignee_unavailable` when the assignee is gone (`checkAssignee`); never hand the run to the built-in agent instead.
- A stopped build is saved only by its requester (`POST /observe/{id}/build/save`); the request stays `failed`, so `succeeded` always means the agent finished.
- A failed request keeps its build for `BuildRetentionDays`; a lost lease or shutdown release keeps it for the next holder.

## Ending

- `Service.recordEnded` is the one place a terminal move records its activity and calls `Threads.RunEnded`, inside a savepoint.
- A chat holds at most one queued turn (`chat_queued_turns`, keyed by `chat_id`), written only by `queued.go`; `recordEnded` marks it due in the ending transaction once no turn of the chat is queued or running, and kicks this server's `RunQueuedTurns`, whose claim waits on that row lock.
  The kick carries the ending run's workspace and starts the turn in it; the loop's periodic pass runs once in each served workspace (`scheduler.PerWorkspace`).
  Every server also polls `ClaimDueChatQueuedTurns` (also a turn whose chat has no active run, for a queue that raced the end) under a `starting_until` lease, and starts it through `Start` as the chat's owner with the row's `client_id`, so a start retried after a crash replays instead of adding a turn.
  A refusal `queuedRefusalOf` names becomes a failed turn (`InsertRefusedChatTurn`) in the transaction that deletes the queued row; any other error retries until `MaxQueuedTurnAttempts`, then fails the turn `internal`.
  Once due or claimed it no longer changes (409 `queued_turn_starting`), and archiving the chat deletes it.
- `sweep` retries missing thread replies for `ReplyRetryFor` (`ListRunsAwaitingReply`), and `MarkRunReplied` sets `thread_replied_at` in the reply's transaction.
- No run resolves a thread.
- Without an LLM provider comments do not enqueue, so turning an agent on never replays old comments.

## Reads

- `ListAgentRequestBuildState` is the only reader of build progress, `continued_by` and `retried_by`, one batch per page.
- `buildState.progressFor` is the one place that nulls the build `title` for anyone but the requester.
- `settled` reads `GetRunSessionSettled` only at the rendered row's claim epoch, without locking the session.
- A running run's `usage` is the session's `live` usage read by `GetRunSessionLive` at the same epoch, and `usageShownTo` keeps its ledger and `focus` for the requester and Admins only.
- A commit and the run's success are two transactions, so between them reads take the result from the marker: `PendingResultOf` (`pending.go`) is the one rule, for the request read and list, the dashboard revisions view and `GET /agents`, that gives a `running` or `canceling` marked run its `settled`, `result_kind`, `result_version`, `intent`, `dashboard_id` and `build_state` (`committed` or `proposed`); its `state`, `url` and `finished_at` wait for the success, and a `version` marker whose version was deleted with its dashboard reports nothing.
- A query step's `evidence_id` is set only by `Steps.LinkEvidence` (`evidence.go`), after a saved finding, fenced on `claim_epoch`; matching is by datasource uid and query text with spacing collapsed.
- Each `admissionCheck` (`outcome.go`) has its own failure message, so `check_failed` names the check.
- `revisions.Request.WriteOrigin` is the one decision of the origin a run's writes record.
- `AssigneeActor` is the one actor derived from a run's assignee.
