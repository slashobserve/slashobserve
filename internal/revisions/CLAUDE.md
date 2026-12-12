# Run queue

`revisions` holds agent requests (runs): enqueue, claim, lease, settle, cancel, retry and continue.
It takes builds through its `Builds` interface (`buildStore` in `internal/app/app.go`) and findings, observations and threads through interfaces (`Conversations`) and `ObserveOptions` funcs.

## One type for a run

- Every caller holds a `Run`, never a `dbsqlc.RunRow`: `RunOf` and `RunResult` are the one mapping from a stored row, and a package outside `revisions` that runs a query itself wraps the result there.
- What a requester sent is `Run.Input` (`Input` has one field per `runs.input` key, reads as the backfills wrote it, refuses an unknown key and checks every limit in `Validate`); never read the stored JSON elsewhere.
- A saved agent chosen for a chat message, a private chat's responder or `POST /observe` is `Input.AgentID` (`WithPickedAgent`) with no `scope.agent` and `runs.agent_id` left to Observer: no triggers, Tell or budget, the writer's access, billed to Observer, a retry, continue or re-run asks `Responders` again and is refused as the pick is (`pickAgain`), and the `run_agents` view names the picked agent (`TestTheInputNamesAPickedAgentWithoutAScheduledScope`).
- A run's steps are read through `Run.Events` (`kind`, `tool`, `status`, `data`, `at`) or `Run.Steps`, which decodes on the call and returns the error, so a list of rows decodes nothing it does not show.
- `placement` sits below `revisions`, so `placement.InheritRestricted` takes a `RunSource` and `revisions.InheritRestricted` is what callers use.

## State and claims

- A run's `state` changes only through `RunMachine` moves, and each queue query is fenced by `RunMachine.From(action)`.
- Every claim names a `Claimant` and takes only rows of its assignee under the claim lock, which is per workspace (`workspace.LockKey`).
- A run is the built-in agent's when it has no agent, or its agent has no grant, no service account and protocol `mcp`; the built-in claim, the module-off refusal and the daily limits say all three, and the sweep expires an unclaimed run whose agent has a grant, a service account or protocol `a2a` (`TestARunAssignedToAnA2AAgentIsNeverTreatedAsABuiltInRun`).
  `run_rows` reads such a run as `assigned_kind` `a2a` with its agent's id, and only the claimant `a2a:<agent id>` claims it, at most `MaxA2AInFlight` (10) running or canceling at once (`TestAnA2AAgentHoldsAtMostTenRunsAtOnce`); an A2A claimant skips the model check, a run started with an `A2A` agent scope gets no model column, and it acts for the requester like an outside agent.
- `input_required` is a run an A2A agent's task parked by asking a question in the run's thread (`AwaitInput`, `ActionAwaitInput`): it holds no lease, claim or token, counts toward no in-flight limit, and `status` reads `running` (`RunOf` derives it from the state, never from the `run_rows` column).
  `LockAsked` and `AnswerAsked` queue it again for a reply from someone who may run the agent, handing the attempt back like a release and keeping the reply in `runs.session.reply`; cancel and the agent's deletion end it like any active run.
- `Service.admit` is the one place a claimed run is checked.
- The daily checks (`spend.go`) run only in `admit`, at a built-in run's first claim (`checksDailySpend`), because a release would skip them at the next claim.
  The daily spend limit is checked first, against `BuiltinSpendSince` from midnight UTC: the cost of finished built-in runs plus each running one's live session cost (`runs.session->'live'`, current attempt); over it the run fails with `daily_spend_limit` and no steps.
  The workspace's agent runs a day limit (`limit.agent_runs_per_day`) is checked next: `CountBuiltinRunsStartedSince` counts the built-in runs started since midnight UTC, this one included and the ones this gate refused left out, and a count above the limit fails the run as `daily_run_limit`; two claims racing at the limit can both be refused, never both let through.
  Both limits are the workspace's own settings (`workspacesettings`, read at the claim) and the sums read the rows of the context's workspace under row-level security.
  A spend or count that cannot be read fails the run as `daily_spend_unread`, never lets it through; a limit that cannot be read releases the run to be claimed again, since it cannot be known that a limit exists.
- `Service.sweep` runs in the `agent_requests_sweep` job and in a claim's transaction at most once every `ClaimSweepEvery` on each server and workspace (`sweepGate`, `TestAClaimSweepInOneWorkspaceNeverSpendsAnotherWorkspacesTurn`), so claim polls do not each sweep under the claim lock; it expires outside runs unheld for `UnclaimedFor` as `agent_unavailable`.
  The claim query itself skips exhausted, canceling and committed runs, so a skipped sweep only delays settling them; an outside run just past `UnclaimedFor` may still go to its own assignee's claim in that window.
- `queue_position` is computed on read, never stored.
- An observe request has no dashboard until it finishes; look up a saved version by request id only.

## Lease and fences

- A claimer holds a run by a `LeaseTTL` lease that each `report_run` renews; a renewal that affects no row drops the attempt's work without finishing or releasing.
- Fence every holder write (lease renewal, steps, build writes, finish, settle, release, run token renewal) on `claim_epoch` in SQL.
- Never fence a holder write on `attempts`, and never lower `claim_epoch`: a release hands the attempt back and the next claim reuses the number under a higher epoch (`TestAHolderWriteIsFencedOnTheClaimEpochAndAReleasedAttemptIsReusedUnderAHigherEpoch`).
- The claim tools match `claim_epoch` when sent and the attempt alone otherwise.
- `runsession.Service.open` checks the epoch on every call; after that check only a commit and a finding carry their own fence, the commit marker.

## Saved version wins

- A commit (`CommitBuild` or its proposal path) and a run's `findings.Save` end their transaction with an epoch-fenced marker (`MarkRunCommitted`, `MarkRunFindingCommitted`); 0 rows rolls back as `ErrBuildLost` or `findings.ErrRunLost`.
- The version insert locks the run row only to number its output, so terminal queries still rely on the marker's row lock to wait for the commit's end.
  They read `coalesce(saved.<x>, r.committed_<x>)` from the re-read locking row, never from a self-join, which sees the old row.
- The marker never sets `dashboard_id`, `result_version` or the state.
- A run's `version` and `proposal` outputs are written only by the insert that carries its `run_id` (`InsertDashboardVersion`, `InsertProposal`), in the same statement, so a run that saved reads its result however it ends; the marker, the success and `KeepBuild` write none (`KeepBuild` only marks the version output partial).
- Every `run_outputs` writer takes its `seq` from `UPDATE runs SET last_output_seq = last_output_seq + 1 ... RETURNING` in the same statement, as steps take `last_event_seq`, so the run row lock serializes writers; never compute `max(seq) + 1` (`TestOutputWritersOnOneRunTakeTheirTurnsAndDistinctSeqs`).
- A marked run is final: never claimed or requeued again, and settled as succeeded once its lease expires (`TestACommittedRunIsNeverHandedOutAgainAndSettlesAsSucceeded`).
- `dashboard_versions.run_id` is unique (`dashboard_versions_run_id_key`): a run commits at most one version.
- A run proposal counts as saved: the run succeeds with `result_kind = 'proposal'` and no `result_version`, and `proposal_id` with its `proposal_state`, merged version and `proposal_withdrawn` is read in `ListAgentRequestBuildState` (its latest proposal by `run_id`), never stored on the run.

## Who may act

- `runAllowed` is the one rule for who may start a run, keyed by `intent` (`ask`, `apply`, `suggest`); `source` is only a label.
  `apply` needs Comment (every revise run commits as a proposal), `suggest` needs Edit, an investigation filing into an observation (`RunTarget.Files`) needs the Editor role, and any other `ask` needs Comment on its subject or the create rule.
- A private ask (a chat `ask` with no `observation_id`, `PrivateAsk`) opens no observation, has no activity owner, and is read only by its requester and Admins; one that is not an investigation skips the investigation caps.
  A private investigation (`kind` `investigate` from `Start` with no `observation_id`) is a private ask that keeps `investigation` true, so the caps, the loop and the structured finding apply; `RunTarget.Private` lets it through with the Viewer role from Home and what a private ask needs on its subject.
- `StartRequest.Assignee` (never read from JSON) gives a chat ask to a connected agent, service account or A2A agent: `startKind` takes only an `ask` for it, as a private ask (about its `observation_id` or `dashboard_id` when given), `checkAssignee` runs before the enqueue, and a built-in agent that is off does not refuse it (`TestAChatAskForAnOutsideAgentIsARunOnlyThatAgentClaims`).
- A chat ask that is not an investigation (`AskedPrivately`) reached through its observation is `redacted` for anyone but the requester and Admins, until a share made before v0.1.8 put it into a thread they can read; a failed thread read counts as unreadable.
  A private investigation that such a share put there is read the same way (`SharedPrivately`, `sharedWith`); its thread readers never get the chat or the ledger (`usageShownTo`).
- Only the requester may cancel or continue: `allowedActions` (`machine.go`) is the one rule, and `requesterRow` answers others 403 (404 for an unseen new-dashboard request).
  Add no way for anyone else to stop a run.
- `keep_build` needs Edit; `POST /dashboards/{id}/suggestions` checks Edit.
- `ReadObserve` (`service.go`) is the one place an Admin reads a request it could not otherwise see, `read_only` with no actions; write and build-save routes use `GetObserve`.
- A dashboard runs one non-suggest request at a time, queuing up to `MaxActive`.

## Scope

- A chat's `scope` is written only by `SetChatScope` and by the request that creates the chat (`takeChat`, which opens it through `Conversations.OpenChat`).
- `inheritChatScope` is the one place a request takes its chat's scope, part by part for what it does not send; a `revise` takes no window and no `as_of`.
- A run stores what it ran with in `scope`; its `context_from`, `context_to`, `time_zone` and `as_of` columns stay what the run uses, and retry, continue and re-run copy all of them (`againScope`).
- A run's `context` column holds the typed references the sender attached (`askcontext.go`); `WithRequestedContext` is the one check, before anything is written.
  It leaves out (`errLeftOut`, counted in `context_dropped`) a reference the requester cannot read, in the same way whether it is hidden or unknown, so nothing leaks; only a malformed reference is refused.
  Retry, continue, re-run and a queued turn keep the references and re-check them for the person starting the new run (`againScope`, `queuedStartRequest`), dropping silently what that person cannot read.
  A `person` or `agent` reference is only a pointer with no effect on what the run reads; `Mentionables` (adapted from `conversations` in `internal/app/app.go`) resolves them by the `@` picker's rules, a person only when the run's dashboard or observation (`WithContextSubject`) is one they can view.
  A `service` reference is checked inline, as on every ask: a sound name and, when given, a parent datasource the requester reads, and never a datasource listing.
  Every other kind is an object: `checkRef` checks only the reference's shape and asks the `objects` registry (`ObjectsWith`, set in `internal/app/app.go`) whether the requester reads it and what it is called; a datasource keeps its uid as its name.
- `build_new` is the requester's choice to build without the existing check: only a request for a new dashboard may send it (400 `invalid_request` otherwise), it is a column and not part of `scope` because a chat never inherits it, and retry, continue and re-run copy it through `againScope`.
- A built-in run records its model in `model` at enqueue (`modelColumn`: the catalogue's default when none was picked) and its `effort` only when one was picked (`effortColumn`, NULL otherwise); `admit` puts the default current at claim on a run with no effort (`RunEffort`; `LLM.QuestionEffort` for an investigation).
  Only the catalogue (`internal/llm/catalogue`, `WithCatalogue`) refuses a model or effort it does not list (400 `model_not_allowed` or `effort_not_allowed`, `checkChoice`); an effort sent alone is checked against the model the request runs on, and a re-run's against its original run's.
  The catalogue is read per workspace (`CatalogueFor`): `WithRequestedChoice` reads it once and keeps it in the ctx, and `runColumns` takes the model and effort from that copy, never a read inside the enqueue transaction.
  Retry, continue, resume and re-run copy both through `againScope` (a re-run may change them); `RunModel` and `RunEffort` put a model or effort no longer listed back on the default, at enqueue, at a queued turn's start and at claim.
  A record provider's model is stored as `<provider uid>/<model>` and the environment's as the bare name, so stored runs from before providers keep meaning the environment provider.
- `Rerun` (`rerun.go`) is the requester's new run of a finished chat ask or investigation with another window, `as_of`, time zone, model or effort, and follows the retry paths (`rerunRow`, `resubmit`); `rerun_of` always names the question's first run (`RerunRoot`).

## Cancel, retry, continue

- Cancel is a state move: a queued run, or a running one with an expired lease, settles `canceled` at once; a live one moves to `canceling` and its worker finishes it.
  The lease renewal returns `cancel_requested_at`, and the first report that sees it answers `canceling` with `stop`.
- The canceled outcome is recorded after the saved-version check (`endingOutcome`), so a version saved first still succeeds the run.
- Conclude (`POST /observe/{id}/conclude`) only sets `conclude_requested_at` on a running investigation of its requester; the lease renewal returns it and every later report answers `conclude: true`, and the agent, not the server, stops reading and saves the finding.
  On an investigation failed with a code in `moreCallsFailures` it is a continue (`continueInvestigation`) whose successor is inserted with `conclude_requested_at` set and `ConcludeExtraCalls`; `concludable` (`machine.go`) decides both cases.
- A run has one successor, held by the unique `runs_successor_key` over `coalesce(continues_id, rerun_of)` for a continue or a retry (a retry is `rerun_of` with `input.retry`) (`TestARunTakesOneSuccessorWhetherItWasRetriedOrContinued`).
- Retry is open to anyone who can see the run and may start that kind, and the new run is the caller's.
- Continue moves the stopped build with `MoveAgentRequestBuild` in the insert's transaction; the stopped request stays `failed`, so its epoch never moves and `succeeded` always means the agent finished.
  The build row keeps Continue and save exclusive: `MoveAgentRequestBuild` needs `build_saved_at IS NULL` and `SaveStoppedBuild` needs its delete to remove exactly one row.
- An investigation has no build: it continues only when it failed with a code in `moreCallsFailures` (with `extra_calls`, 1 to `MaxExtraCalls`) and resumes only with one in `resumeFailures`; both are a successor with `continues_id` filed into the same observation, and `continuable` and `resumable` (`machine.go`) decide, so `allowed_actions` stays the one source of what is offered.
- A chat question with no dashboard and no build to continue (`chatQuestion`) resumes when it failed with a code in `questionFailures` after at least one tool call (`made_calls` from `ListAgentRequestBuildState`); the successor is a `continues_id` run in the same chat through `resubmit`, and a refusal or a forbidden requester only retries.
- The continue note passes `CheckContinueNote` and is stored only in `continue_note`.
- Retry and Continue copy the thread message, context and assignee, and refuse 409 `assignee_unavailable` when the assignee is gone (`checkAssignee`) or, for an A2A agent, when `A2ARunnersWith` (studio's `MayRunA2A`, who may Run now) refuses or is not set; never hand the run to the built-in agent instead.
- A stopped build is saved only by its requester (`POST /observe/{id}/build/save`); a failed request keeps its build for `BuildRetentionDays`, and a lost lease or shutdown release keeps it for the next holder.

## Ending

- `Service.recordEnded` is the one place a terminal move records its activity and calls `Conversations.RunEnded`, inside a savepoint.
- A chat holds at most one queued turn and each of its threads at most one more, a `messages` row with state `queued` and, for a thread's, its root as `thread_id` (`messages_queued_key`); a thread's waits only for the runs of that thread and its root's own run, and starts through `Start` with the row's `thread_id`; its prompt in `body`, its kind in `refs.run_kind` and its context in `refs.objects`, written only by `queued.go`; `chat_queued_turns` is no longer written or read; `recordEnded` marks it due in the ending transaction once no turn of the chat is queued or running, and kicks this server's `RunQueuedTurns`, whose claim waits on that row lock.
  The kick carries the ending run's workspace and starts the turn in it; the loop's periodic pass runs once in each served workspace (`scheduler.PerWorkspace`).
  Every server also polls `ClaimDueChatQueuedTurns` (also a turn whose chat has no active run, for a queue that raced the end) under a `starting_until` lease, and starts it through `Start` as the chat's owner with the row's `client_id`, which turns the queued message into the sent turn, so a start retried after a crash replays instead of adding a turn.
  A refusal `queuedRefusalOf` names becomes a failed turn (`InsertRefusedChatTurn`), which turns the queued message, locked by `HasQueuedChatTurn`, into the sent turn and clears its queued-only fields, as a started turn's `InsertChatTurnMessage` does; any other error retries until `MaxQueuedTurnAttempts`, then fails the turn `internal`.
  Once due or claimed it no longer changes (409 `queued_turn_starting`), and archiving the chat deletes it.
- `notifyPlaced` (`chatevents.go`) is the one place a run's message tells the chat's stream (`GET /chats/{id}/events`): `chat.message` with the chat, message and thread ids, and `thread.digest` when the message sits in a thread, in the transaction that places the run, never with message text; `CanReadChat` is the stream's access check, the same rule as `Chat`.
- `sweep` retries missing thread replies for `ReplyRetryFor` (`ListRunsAwaitingReply`); a run counts as replied once its reply is a `messages` row with its `run_id`, and an abandoned reply is a `note` event.
- No run resolves a thread, and without an LLM provider comments do not enqueue, so turning an agent on never replays old comments.

## Reads

- `ListAgentRequestBuildState` is the only reader of build progress, `continued_by` and `retried_by`, one batch per page; `buildState.progressFor` is the one place that nulls the build `title` for anyone but the requester.
- `settled` reads `GetRunSessionSettled` only at the rendered row's claim epoch, without locking the session; a running run's `usage` is the session's `live` usage read by `GetRunSessionLive` at the same epoch, and `usageShownTo` keeps its ledger and `focus` for the requester and Admins only.
- A commit and the run's success are two transactions, so between them reads take the result from the marker: `PendingResultOf` (`pending.go`) is the one rule, for the request read and list, the dashboard revisions view and `GET /agents`, that gives a `running` or `canceling` marked run its `settled`, `result_kind`, `result_version`, `intent`, `dashboard_id` and `build_state`; its `state`, `url` and `finished_at` wait for the success, and a `version` marker whose version was deleted with its dashboard reports nothing.
- `ListChatActivity` is the one reader of a chat's `threads` (total, running, open, resolved) and `participants` (up to 5 distinct authors among the chat's latest 200 sent messages of kind `message` or `run`, earliest of those first), one batch per page and for `GET /chats/{id}`; a thread is a top-level message that is a `card_threads` root, has a sent `message` or `run` reply or has a run with it as `thread_id`, and `running` means a queued or running run in it (read through `messages_conversation_created_idx` and `messages_top_level_created_idx`; `TestAChatListCountsItsThreadsByState`, `TestOnlyAReadableReplyMakesATurnAThread`, `TestParticipantsComeFromTheMostRecentTwoHundredMessages`, `TestAPrivateChatCountsOnlyTheTurnsThatBecameThreads`).
  A message a run wrote counts for that run's agent (`run_agents`: `agent_kind`, name, and no id when the agent has no row), never for the person who asked, and `Participant` carries no tint: the web derives it with `personTint`; `ListChats` and `CountChats` leave out a saved agent's shared chat, while a private chat about a saved agent stays (`TestASavedAgentsSharedChatIsNeverListedAndItsPrivateChatsAre`); the About filter is `subject` (`home`, `dashboard[:id]`, `observation[:id]`, `proposal[:id]`, `agent[:id]`), with no filter meaning anything.
- A query step's `evidence_id` is set only by `Steps.LinkEvidence` (`evidence.go`), after a saved finding, fenced on `claim_epoch`.
- `revisions.Request.WriteOrigin` is the one decision of the origin a run's writes record, and `AssigneeActor` the one actor derived from a run's assignee.
