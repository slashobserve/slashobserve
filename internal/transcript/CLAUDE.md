# Transcript

`Builder.Build` turns one run into a `RunInput`: the eight layers of what the run receives, built on the server, never by the model.
`revisions` and `conversations` never import this package (`internal/surface/boundaries_test.go`); it reads the conversation tables through its own queries in `internal/db/queries/transcript.sql` and the objects through `internal/objects`.

## Layers

| # | Layer | Holds | Budget |
|---|---|---|---|
| 1 | `definition` | what kind of agent runs, its name, instructions and a one-sentence scope | 2500 |
| 2 | `subject` | the card of the conversation's subject | 2000 |
| 3 | `cause` | the message that started the run with its typed refs, or the wake | 1500 |
| 4 | `thread` | the replies of the run's thread, oldest first | 6000 |
| 5 | `chat` | the thread's root and the chat's digests, or an inline run's last messages | 4000 |
| 6 | `siblings` | digests of the other threads beside the run | 1500 |
| 7 | `references` | cards for the objects the cause names | 2500 |
| 8 | `changes` | what changed in the activity log since the run's bookmark | 1500 |

- The budgets are the one table `budgets` in `budgets.go` (`TestTheBudgetsAreTheOneTable`); `DefaultTotal` is 15000, less than their sum, so the total cuts too.
- A size is the bytes of an item's fields plus a fixed framing per item (`cut.go`), so a budget bounds the text a layer adds, not its exact JSON.
- `Build` refuses a run with no conversation or no result to save (`ErrNoInput`, so a suggest run has no input) and a run with no access (`datasource.ErrNoAccess`) (`TestBuildRefusesARunWithNoChatNoResultOrNoAccess`).
- A failed read of any layer fails the whole build (`TestAFailedReadOfAnyLayerFailsTheBuild`); a layer is never silently empty because a query failed.

## Budgets and the cut order

- `Fit` is the one place anything is cut, and it never changes its input (`TestFitNeverChangesItsInput`).
- Layers 1 to 3 are never dropped: refs and links are dropped from the end before text, so the question or the card's text keeps up to half the layer, then the fields are trimmed to the budget, with the wake's fields and an anchor over 800 bytes capped first (`TestLayersOneToThreeAreTrimmedNeverDropped`, `TestALongQuestionKeepsAtLeastHalfTheLayerBesideManyRefs`).
- Layers 4 to 8 are cut in `cutOrder`: changes first, then references, siblings, chat and thread last.
  Each is cut to its own budget in that order, then to what the total leaves, in the same order (`TestTheTotalCutsChangesFirstThenReferencesSiblingsChatAndThread`).
- Siblings, references and changes lose their last entries.
- The thread first replaces its oldest messages by their digests, which also drops their reactions, and only then drops the oldest message that has none (`TestOldestMessagesBecomeDigestsBeforeAnyIsDropped`).
- The chat loses its oldest messages, then its oldest digests, then its root (`TestTheChatLosesMessagesThenDigestsThenItsRoot`).

## The sibling rule per subject kind

- A run reads the siblings of its subject's shared chat, found by `GetSiblingChat`; a subject with no shared chat has none.
- Home has no shared chat, so a private Home chat sees no other chat (`TestAPrivateHomeChatSeesNoOtherChat`).
- A dashboard, observation or proposal gives the open threads of its Discussion: top-level messages not resolved that have a reply or a digest, at most 10, never the run's own thread (`TestADashboardRunSeesTheOpenThreadsOfItsDiscussion`, `TestADashboardRunSeesOnlyItsOwnDashboardsDiscussion`).
- A run that picks a saved agent (`Source.Picked`, from `Input.AgentID`) reads that agent's name and instructions with the writer's own folders as its scope (`ReadPickedDefinition`, never the agent's folders or datasources) but keeps the chat's bookmark and no folder scope, as an Observer run does, so it never moves the agent's own bookmark (`TestBuildGivesAPickedSavedAgentItsDefinitionAndTheChatsBookmarkNotTheAgents`).
- A saved agent gives its last 5 wakes, then up to 5 earlier wakes of the same trigger through `agent_trigger_firings.message_id`, skipping refused wakes and repeating none (`TestASavedAgentRunSeesItsLastFiveWakesAndEarlierWakesOfItsTrigger`, `TestTheEarlierWakesOfATriggerKeepTiesSkipRefusalsAndRepeatNoWake`).
- A thread already in layer 5 is dropped from the siblings (`place` in `build.go`).
- A root with no digest of its own reads as its text cut to `digest.MaxText`.
- The chat layer of a run that starts a turn also carries the answer of the chat's last succeeded turn as a `run` message cut to `chatAnswerCut`, or `Saved version N of the dashboard: summary` when it has no answer, and nothing when that answer stays with Admins (`lastTurnMessage`, `TestTheChatLayerOfAChatTurnCarriesTheAnswerOfItsLastTurnAndNoOther`).
- A `run` message of the thread layer reads as its run's answer prose cut to `chatAnswerCut`, not as the "Answered." it was written with, and as written when that answer stays with Admins (`TestTheThreadLayerShowsTheAnswerOfARunMessageCutAndNotOneKeptWithAdmins`).
- `ThreadContext` splits the thread layer at the cause's time, because `ListThreadLayerMessages` leaves the cause out; a message written after the cause but before the run began reads as posted after the request (`TestARerunReadsTheRepliesPostedAfterItsRequestAsLaterOnes`).

## Who may see what

- One title rule decides every title: `objects.Reader.TitleRule`, with the run's `Reader` built from its audience (`Reader{InRun: true}`).
  The folders the run writes in and the objects it is about (the subject and the observation it was asked on) show their titles whatever the audience (`View.titles`, `TestTheRunsSubjectAndWriteFoldersShowWhateverTheTitleRule`).
- A card the rule leaves out is counted in `left_out`, never shown; the run's subject and references go through `readCard`, so neither can name a title its reader may not see (`TestARestrictedReferenceCardIsLeftOutByTheTitleRule`).
- The definition lists only folder names the rule shows, and an agent's own folders are not filtered by the requester's access (`TestBuildLeavesOutWhatAnAdminOnlyFolderHoldsUnlessTheRunWritesThere`).
- The requester's folders are read once (`Levels`) and a failed read fails the build (`TestBuildFailsWhenTheRequestersFoldersCannotBeRead`).
- Every read is bounded by `PlaceRequest.Before`, the later of the cause's time and the run's creation, so a message written after the run started never reaches it; a place with no cutoff is refused (`ErrNoCutoff`, `TestAPlaceWithoutACutoffIsRefused`).

## What each layer leaves out

`left_out` in `run_input.v1` counts, per layer, what the run could have had and did not; the tools `read_thread`, `read_chat` and `describe` fetch more.

- Definition: admins-only folder names, trimmed instructions or scope, a name cut to 200.
  Observer's instructions are empty; its fixed rules live in the harness's system text, not here.
- Subject: the card when it is hidden or unreadable (Home has none and counts nothing), then links from the end, then text and title.
- Cause: refs and wake fields over their caps, and an anchor over 800 bytes.
  A ref's stored name is always dropped, because a name is a title; the reference cards carry the titles the rule allows (`unnamed`).
  The anchor's `block_id` moves to `pointer.block_id`.
- Thread: replies before the cause beyond the newest 200, plus what the budget cut; the cause message itself is not repeated, and only sent messages count.
- Chat: for a thread, its root unless the root is the cause, and at most 10 digests of other threads of the chat; for an inline run, the last 6 messages and runs, prompts cut at 600 and answers at 1200.
  The read limits are not counted in `left_out`, only what the budget cut.
- Siblings: only what the budget cut, for the same reason.
- References: a card the rule or the access leaves out, and cards over the budget.
  Each card is at most 600 bytes, a ref with no id or naming the subject or an earlier ref is skipped without a count, and an unknown kind is skipped too.
- Changes: groups cut at the budget (`Summary.Cut`).

## run_input.v1

- `Version` is `run_input.v1`; the shape is defined once as `RunInputV1` in `api/openapi.yaml`, mirrored by zod in `harness/src/protocol.ts`, and pinned by the goldens in `spec/examples/run_input` (`TestEveryGoldenRoundTripsThroughRunInput`, `api/run_input_test.go`).
  A change to a field changes all four together.
- `run` names the run, its kind and intent, and its `place` (chat, thread and message).
- `finish` names what the run must save and the tool that ends it: `save_answer`, `proposal` or `version`, ending with `finish_run`; `SourceOf` derives it from the request's intent and source (`TestSourceOfNamesWhatTheRunMustSave`).
- A thread message carries its reactions as one line such as "👍 3, 👀 1"; a reaction never wakes an agent.
- `Seen` is the activity position `Build` read for layer 8; it is not part of the JSON.
- The harness renders the layers one renderer each (`harness/src/brief/runinput.ts`), escaping request tags in every layer.

## The bookmark

- Layer 8 is built in Go from the activity log, never by a model: `Changes` pages `activity.Store.Next` from the bookmark and groups events by object kind, such as "3 dashboards changed (checkout latency: 2 changes, ...)".
- The bookmark is the position `(xid, seq)` last seen: `agents.seen_xid` and `seen_seq` for an agent of any kind, `conversations.seen_xid` and `seen_seq` for Observer, so each person's conversation sees what changed since it last ran (`TestBuildReadsTheObserversBookmarkFromItsChat`).
- A run with no bookmark, a bookmark older than 30 days and a bookmark whose log row was pruned each read only the last 7 days; the age is the bookmark row's own time (`TestAFirstRunReadsOnlyTheLastSevenDays`, `TestABookmarkOlderThanThirtyDaysReadsOnlyTheLastSevenDays`).
- Only rows of finished transactions are read, so a late commit appears once and never behind the bookmark (`TestATransactionThatCommitsLateAppearsOnceAndNeverBehindTheBookmark`).
- The audience is the requester's, narrowed for an agent with a scope to its own read and write folders; an unscoped agent reads what the requester reads (`TestAScopedAgentSeesOnlyChangesInItsOwnReadAndWriteFolders`, `TestAnUnscopedAgentSeesEverythingTheRequesterSees`).
  A change with no folder, or in an Admins-only folder the title rule hides, is never shown, even to its actor (`TestAChangeWithNoFolderOrForAdminsOnlyIsNeverShownEvenToItsActor`).
- The budget cuts the summary at an event and returns the position of the last event it kept, so the next read continues without repeats (`TestTheBudgetCutsTheSummaryAndTheNextReadContinuesWithoutRepeats`).
