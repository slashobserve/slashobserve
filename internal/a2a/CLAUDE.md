# A2A

A2A is how an outside agent hands Observer a task (inbound) and how Observer talks to an outside agent (outbound).
The root package is the outbound client, `serve` is the protocol server over a port, `inbound` is that port over the caller's runs, and `internal/app` joins the port to the database.

| Package | Is | Knows about |
|---|---|---|
| `a2a` | the only A2A client: card, `Dial`, the `Agent` calls, `Handoff`, push reading, state mapping | `egress`, never runs, conversations or revisions (`internal/CLAUDE.md`) |
| `a2a/serve` | the only A2A server: our own `a2asrv.RequestHandler` over the `Tasks` port, the card, both bindings | no database, runs or auth |
| `a2a/inbound` | `Tasks`, the `serve.Tasks` port over a `Runs` interface; `Guard`, `WhileOn`; the push `Deliver` loop | `auth` for the principal and `serve` |
| `a2a/a2atest` | the scripted fake agent every client test uses | |
| `internal/app` (`a2atasks.go`, `a2apush.go`) | `a2aRuns` (the `Runs` and `Pushes`), `a2aCallers`, `a2aPoster`, the mounts and the push job | `revisions`, `answers`, `auth`, `secretkeys`, `egress` |
| `internal/studio` (`a2a.go`) | the registry of outside agents | the client only to read a card |

`a2aproject/a2a-go` is imported only under `internal/a2a`.

## Inbound: a task is a run of the caller

- `a2aRuns.Start` starts a run through `revisions.Service.Start` as the caller, with `revisions.WithA2ATask` in the context, which stores the run with origin `a2a` (`store.go`, `TestAnA2ATaskIsARunOfItsCallerInItsOwnThread`).
  Every check a person's start meets applies, because it is the same call.
- The task id is the run id and the context id is the run's thread, or the run's own id when it has none (`runOf`).
  A message with no `contextId` opens a new chat; a `contextId` starts the run in that thread; a `taskId` is `Continue`, which starts a new run, with a new task id, in the thread of the task it names, and refuses a `contextId` that is not that thread's (`TestTheContextIsTheThreadAndATaskIDStartsAFollowUpInIt`).
- The three skills are `ask`, `investigate` and `build-dashboard`, chosen by a `task.v1` data part with `skill`, `dashboard_id` and `observation_id`; `ask` is the default (`startOf`).
  A message with no text, another data schema, an unknown skill, both a dashboard and an observation, or a build with a subject is refused as invalid or unsupported before any run starts (`TestMessagesTheTasksCannotTakeAreRefused`, `TestBuildADashboardTakesNoSubject`).
- The card lists these skills, streaming, push, a bearer scheme and the server's OAuth issuer, and is the one route with no `Guard` (`a2aMounts`, `serve/card.go`, `TestTheCardAdvertisesStreamingPushAndTheThreeSkills`).
  In a multi-workspace server each workspace has its own card and endpoints under `/w/<slug>` (`CardConfig.base`).

### States and results

| Run | Task |
|---|---|
| `queued` | submitted |
| `running`, `canceling` | working |
| `succeeded` | completed |
| `canceled` | canceled |
| `failed`, any other | failed |

- `stateOf` is the one mapping, and `runStates` is its inverse for the list filter; a task that is canceling still reads working until it stops.
- A `failed` run carries its error as the task message; otherwise the message is the answer's title (`taskOf`).
- `Get`, `List` and the final stream events fill results; a list fills them only with `includeArtifacts`.
  Results are an `answer` artifact (the markdown plus an `answer.v1` data part from `answers.JSONOf`) and a `links` artifact: the chat, the dashboard the run committed and the observation that holds a saved finding (`a2aRuns.runOf`, `TestAStreamSendsEachStateThenTheArtifactsBeforeTheEnd`).
- A blocking send waits through `Subscribe` until the task settles, meaning a final state, input required or auth required, unless the request asks to return immediately (`requestHandler.settle`, `TestABlockingSendWaitsUntilTheTaskSettles`).
  Subscribing to a finished task is unsupported (`TestSubscribingToAFinishedTaskIsUnsupported`).

### A caller sees only its own tasks

- `Runs` answers `a2a.ErrTaskNotFound` for a run of another requester or one that did not start over A2A (`GetA2ATask` checks the origin and `isRequester`; `ListA2ARuns` and `CountA2ARuns` filter on both) (`TestAnA2ATaskIsARunOfItsCallerInItsOwnThread`).
- A list is newest first by `(created_at, id)` with a time cursor; a page token the server did not give is refused (`ListA2ATasks`).
  The default page is 50 (`defaultPageSize`), the handler clamps the request at 100 (`maxPageSize`) and the query clamps again (`TestAListPageSizeIsClamped`).
- `Cancel` calls `revisions.Service.Cancel` as the caller; a finished run answers `ErrNotCancelable`.
- Starts, cancels and push changes are audited as `a2a.task_start`, `a2a.task_cancel` and `a2a.push_config`; the push event holds only the host and whether it was deleted (`internal/audit/catalog.go`).
  An audit write that fails is logged as a warning and never fails the call, and a server without the audit module skips it (`a2aRuns.record`).

## Who may call

- The mounts are the card at `/.well-known/agent-card.json`, JSON-RPC at `/a2a` and REST at `/a2a/v1`, each `InWorkspace`; all three answer 404 `agent_off` while the built-in agent is off (`WhileOn`, `TestWhileTheAgentIsOffEveryRequestIsNotFound`).
- `Guard` accepts a service-account key or an OAuth access token from the server's own issuer, and nothing else: another principal kind, an unknown credential or an OAuth token of another workspace than the path is 401 and the credential goes to `auth.RejectCredential` (`ofNamedWorkspace`, `TestACallerOfAnotherWorkspaceThanThePathIsRefused`).
- A service account must also have `takes_a2a_tasks`, or the call is 403 `a2a_not_allowed`; an OAuth caller is a person and needs no switch (`TestOnlyAKeyWithTheSwitchOrAnOAuthCallerReachesTheTasks`).
- The switch is read from the database on every request through `auth.Service.TakesA2ATasks`, never cached, so an Admin turning it off takes effect on the next call; a missing account reads as off.
- The switch is off by default (migration `00096_service_account_takes_a2a_tasks.sql`) and only an Admin changes it: `POST` and `PATCH /api/v1/service-accounts` are `RoleAdmin`, and the change is an activity event with the before and after (`AuthChanges.ServiceAccountUpdated`).
  A provisioned account takes it from `takesA2ATasks` in its file and the API refuses to change it (`errProvisioned`).
- The run is the caller's: a service account's role and an OAuth person's role decide what the run may read and write, as for any run they start.
- Every response from `Guard` carries `Cache-Control: no-store`.

## Streams

- `SubscribeToTask` and `SendStreamingMessage` end in `inbound.Tasks.Subscribe`: a task snapshot first, then a status update for each change of state, then, on a final state, the artifacts with `last` set, then the final status (`follow`).
  A change inside the working state (running to canceling) is not an event.
- A stream waits on the broker's wake channel for the workspace and also polls every 2 seconds (`defaultPoll`), so a lost wake only delays an update; with no broker, or when following fails, it polls alone (`a2aRuns.Changes`).
- A caller holds at most 10 streams open per server process (`defaultStreams`, `WithStreamLimit`), counted per principal kind and id; the eleventh answers `serve.Unavailable`, and a closed stream frees its slot (`TestACallerHoldsOnlyAFewStreamsOpenAtOnce`).
  The count is in memory, so a second server process counts again.
- On every poll tick the stream asks `WithStillAllowed` whether the caller still takes tasks: a service account whose switch went off, or whose lookup failed, gets `Forbidden` or that error and the stream ends within one tick; an OAuth person is not rechecked (`stillTakesTasks`, `TestAStreamEndsWhenItsCallerNoLongerTakesTasks`, `TestAStreamEndsWhenTheSwitchCannotBeRead`).
- A `Tasks` implementation honours its context in `Subscribe` and ends at a settled state even if the port stays open (`TestSubscribingStopsAtASettledStateEvenIfThePortStaysOpen`).

## Push notifications

- A task keeps one push config, set with the message that starts it or with `CreateTaskPushConfig`; setting another replaces it and delete clears it (`TestATaskKeepsOnePushConfigThatCanBeReplacedReadAndDeleted`).
  The id defaults to `default`, the url must be https with no user info, and credentials need their scheme (`pushOf`).
- The config is sealed with `sealed.PurposeA2APushConfig` and the run id and stored in `runs.push_config`; it is returned only to the task's own caller, who created it, and a key reseal covers it (`a2aRuns.SetPush`, `secretkeys/reseal.go`).
- A start whose push config cannot be sealed or stored cancels the run and fails with an internal error, so a caller never holds a task it will not hear about (`TestATaskWhosePushConfigCannotBeKeptIsCanceledAndTheCallerToldSo`).
  An idempotent replay of a start sets no push and writes no audit event (`Started.Replayed`).
- The `a2a_push` job runs every minute for each workspace while the agent module is on (`registerA2APushJob`).
  `Deliver` asks `Due` for finished runs with a config and posts each one `{"task": ...}` as a stream response, with `Authorization: <scheme> <credentials>` when set and `X-A2A-Notification-Token` when a token is set (`settle`, `TestAFinishedTaskIsPushedWithItsCredentialsAndToken`).
- `a2aPoster` sends through `egress.Client.Send`, so the address's domain must be on the workspace allowlist (`docs/operate/outbound-access.md`).
  An invalid url, a domain off the list, a blocked address or a redirect is `ErrUndeliverable`, and so is an answer of `4xx` other than 408 and 429; each is logged and dropped.
  Any other failure is retried on the next minute until an hour after the run finished (`PushGiveUp`), then logged and dropped (`TestAPushIsRetriedUntilItLandsIsRefusedOrIsTooOld`).
- A delivered, dropped or given-up push is cleared with `A2APushDone`, which clears the row only while its sealed value is unchanged, so a config set since `Due` survives.
  If the clear fails the push is sent again, so delivery is at least once (`TestEveryDuePushIsTriedAndFailuresToForgetAreReported`).

### Expiry

- `Due` first clears every push config whose run finished more than 2 hours ago (`a2aPushWindow`, `ExpireA2APushes`), whether or not it could be sent, then lists at most 100 due pushes, oldest first (`a2aPushBatch`, `ListDueA2APushes`).
  No sealed push secret outlives its task's window, and rows that can never be sent cannot hold the batch (`TestAPushConfigOutlivingItsDeliveryWindowIsClearedWhetherOrNotItCouldBeSent`).
- A config that cannot be opened or read, a requester that is gone and a run that is no longer an A2A task of its requester are dropped at once with a warning (`duePush`, `TestAFinishedTasksPushIsDueOnceAndOneThatCanNeverBeSentIsDropped`).
- A config whose key lookup failed (`sealed.ErrKeyLookup`) is kept and retried, because that error is a database failure and the 2-hour expiry bounds it.
- No log line holds a push address or a secret: failures are logged with the run id and status only (`pushAttrs`).

## Failure handling

- `serve` shows a caller only what it may see: a `serve.Invalid`, `Forbidden`, `Unsupported` or `Unavailable` refusal carries its public text, a port sentinel (`a2a.ErrTaskNotFound` and the rest in `portErrors`) maps to its A2A error, and anything else is `internal error`, logged by type only through a handler that scrubs errors at every depth (`failures`, `scrubbed`, `TestFailuresKeepsOnlyWhatTheCallerMaySee`, `TestAPortErrorNeverReachesTheLogWithItsText`).
- A panic in a handler or a stream is logged by type and answers `internal error` (`TestAPanicInTheStreamIsLoggedByTypeOnly`).
  A client that goes away is a debug line, not an error (`TestFailuresLogsAGoneClientAtDebugOnly`).
- `startRefusal` turns the run service's reply into a refusal: 403 is `Forbidden`, 429 and 503 are `Unavailable`, any other status below 500 is `Invalid`, and the rest stays an internal error (`TestAStartTheServerCannotTakeNowIsUnavailable`).
- `Guard` answers a failed credential or switch lookup with 500 `internal` and logs `a2a_auth_failed`, never the credential (`TestAFailedLookupIsAnInternalError`).
- A request with no `A2A-Version` header, a message that cannot be understood and a push config with no task are refused before the port is reached (`TestARequestWithoutTheVersionHeaderIsRefused`, `TestAMessageThatCannotBeUnderstoodNeverReachesThePort`).

## Outbound: the client and the registry

The server hands the runs of an A2A agent to it over A2A, and `internal/a2adispatch` is the only caller of `Handoff` and `SetReachable`.
Nothing calls `ReadPush` or `VerifyPush` outside tests yet.
- The `a2a_dispatch` job (`a2adispatch.Job`, every `Every`, registered by `module.registerA2ADispatch` in `internal/app`) runs `Dispatcher.Pass` in every served workspace (`TestEveryServedWorkspaceGetsAPass`).
  A pass lists the workspace's A2A agents; for each it follows the runs the agent holds, then takes queued runs one by one and hands each over with `Send` (`dispatch`, `handOff`).
- A run is handed over at most once per claim: `handOff` marks the run as being sent before it calls the agent, and a send that gets no answer in time ends the run with `agent_failed` instead of sending it again, because the agent may have taken it (`TestAHandoffThatGetsNoAnswerInTimeIsNeverSentAgain`).
- The task the agent answers with is kept in the run's `a2a` session record with its claim epoch, and `follow` polls it with `GetTask` and moves the run by the task's state (`a2a.Outcome`).
  A follower acts only on a run whose claim epoch it owns, so a run another pass has just claimed, or one with the task of an earlier claim, is left alone and only its lease expiring hands it back (`TestAFollowerLeavesARunWhoseClaimItDoesNotOwn`).
- `SetReachable` moves an agent between `active` and `unreachable`: a send that fails in transport or times out, a poll that times out, and a dial that fails mark it unreachable, and an unreachable agent takes no run until its card answers again (`TestAnAgentThatCannotBeReachedIsMarkedAndItsRunHandedBack`, `TestAnAgentThatCannotBeDialedIsLoggedOnceAndADeletedAgentIsForgotten`).

### The registry (`internal/studio/a2a.go`)

- An outside agent is an `agents` row with protocol `a2a`, created from its card by an Admin only, at most 20 a workspace (`createA2A`, `MaxA2AAgents`, `a2a_agent_limit`).
- Adding or changing one fetches the card and dials it with the chosen auth kind before anything is stored, so a card the client could not use is refused with `a2a_card_unreachable`, `a2a_card_refused`, `a2a_card_invalid`, `a2a_no_supported_binding` or `a2a_auth_not_offered` (`fetchCard`, `cardRefusal`).
- The credential is sealed with `sealed.PurposeA2AAgentSecret` and the row's id, and only `A2AAuth` opens it; a refetched card that would send a kept credential to another host is refused with `a2a_secret_needed` (`CredentialHosts`, `sameCredentialHosts`).
  The rest of the registry's rules are in `internal/studio/CLAUDE.md`.

### The client

- `FetchCard` reads `/.well-known/agent-card.json` (or the given path) through `egress.Client.FetchAuthorized`, at most 256 KiB, never cached, never following a redirect (`TestACardFetchIsNeverCached`, `TestAnAgentRedirectIsNotFollowed`).
  `ParseCard` takes the first interface that is JSON-RPC or HTTP+JSON, protocol major version 1, at an https url, or http only when private addresses are allowed (`supportedInterface`).
- `Dial` refuses an insecure endpoint, then builds a client over `egress.Client.CallTripper`, or `PrivateCallTripper` only when the agent allows private addresses (`TestOnlyAnAgentThatAllowsPrivateAddressesGetsThePrivateTripper`).
  A credential goes only to the card's endpoint host and, for OAuth client credentials, its token host, and both go through the allowlist (`Card.CredentialHosts`, `TestACredentialGoesToTheEndpointAndTheTokenURLHosts`).
- The auth kinds are none, bearer, API key in a header the card names and OAuth2 client credentials; a kind the card does not declare is `ErrNoAuthScheme` (`credentials`, `TestAnAuthKindTheCardDoesNotDeclareIsRefused`).
  A token is cached until it expires, fetched with the caller's context and a 30 second timeout, and only a refused client is `ErrUnauthenticated`; other failures are unreachable (`tokenCache`, `tokenError`).
- `Send` asks the agent to return immediately; an agent that answers with a message instead of a task reads as a completed task (`replyTask`).
  `Stream`, `Get`, `Cancel` and `SetPush` are the other calls; a stream to an agent without streaming answers with the final task (`TestStreamingToAnAgentWithoutItAnswersWithTheFinalTask`).
- `Handoff.Message` is the message a run becomes: the cause as text, the thread as the context, a `run_input.v1` data part and an `mcp_session.v1` part with the session url, token and expiry (`TestAHandoffCarriesTheThreadCauseRunInputAndSession`).
- `Outcome` is the one mapping from an agent's state to a move of the run: submitted and working keep it working, input required waits, auth required fails it as an authentication failure, completed completes, canceled cancels, and everything else, including rejected and unknown, fails it (`TestEveryTaskStateMapsAsTheBriefSays`).
- `ReadPush` turns a push body into an event with a key of the task id and the body's hash, so only a redelivery of the same body shares a key; `VerifyPush` accepts only the run's bearer token, compared in constant time (`TestPushesAreVerifiedAndADuplicateIsRecognised`).

### Failures of the client

- Every error leaves `classify` as one of the package's sentinels, never the agent's own text (`TestAgentErrorsBecomeOursWithoutTheAgentsText`): unauthenticated, task not found, not cancelable, push not supported, unsupported, too large, unreachable or a plain failure.
  A canceled or timed-out context surfaces as itself, so a caller can tell its own cancel from the agent's failure (`TestAnOversizedAnswerIsRefusedAndACanceledCallSaysOnlySo`).
- A 5xx answer, a network error and an egress refusal are `ErrUnreachable`, joined with the status or the egress cause so an Admin sees why (`unreachable`, `TestAnAgentThatFailsOrIsDownIsUnreachable`).
- A response body over 4 MiB is `ErrTooLarge`; an event stream is not capped (`bounded`, `TestABodyPastFourMiBIsRefusedButAStreamIsNot`).
- Credentials never go over plain http unless private addresses are allowed (`TestCredentialsNeverGoOverPlainHTTPUnlessPrivateAddressesAreAllowed`), and a metadata address is refused for the card and for calls (`TestAMetadataAddressIsRefusedForTheCardAndForCalls`).
