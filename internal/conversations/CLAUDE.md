# Conversations

`Service` is the one writer of threads, which are rows of `messages` and `conversations`; it takes access from the target packages' `Access` methods.
`Asks` posts a message and decides who it asks, `Runs` is the hook `revisions` calls, and the subpackages are `subject` (locks and shared conversations), `place` (where a run answers), `digest` (the thread summary) and `contract` (the recorded API answers a change must keep, `TestTheFixtureAnswersAsRecorded`).
Chats, queued turns, evidence pins and the chat stream are written by `revisions`, `pins` and `events/stream`; this guide says how they meet the messages and where their rules are pinned.

## The model

| Thing | Is | Lives in |
|---|---|---|
| Conversation (a chat) | one row per chat: `subject_kind` (`home`, `dashboard`, `observation`, `proposal`, `agent`), `visibility` (`private` or `shared`), the owner, `responder_id`, `scope`, `last_message_at` | `conversations` |
| Subject | what a shared chat is about; at most one shared conversation per subject | `conversations_shared_subject_key` |
| Message | one row: `thread_id` is empty for a top-level message and the root message's id for a reply; `kind`, `state` (`sent` or `queued`), `refs` (mentions, anchor, objects, `run_refusal`), `digest`, `last_reply_at`, the resolved columns, the thread's `agent_id` and `agent_off`, `client_id` | `messages` |
| Thread | a top-level message and its replies, named by the root message's id; an observation's page discussion has no root message and is named by its conversation's `page_thread_id` | `messages`, with `conversations.page_thread_id` |
| Turn | a message that started a run; the run holds `conversation_id`, `message_id` and `thread_id` | `runs` |

- A reply's `thread_id` is a message of the same conversation (the `messages_thread_id_fkey` key) and a reply holds no resolved, `digest` or `last_reply_at` column (`messages_reply_check`).
- A private chat's top-level messages are its turns; a thread there exists when a run is placed in one (`place.For`).
  In a shared chat every top-level message is a thread, opened by `Asks.OpenThread`.
- New code reads `messages`: a thread's root is `COALESCE(thread_id, id)` of any message of the chat (`GetThreadRootInChat`).
  A thread's root state (`GetThread`, status, agent) and the thread a message is in (`GetThreadOfMessage`) come from the `thread_roots` view over `thread_homes`, the root message and its conversation, and no longer from `threads`; the resolver's origin is in the root's `refs.resolution`.
  `thread_homes` says where a thread lives: a top-level message of a shared dashboard, observation (with an anchor of its own in its refs, since a page message that mentions a block carries only `block_id`), proposal or Home conversation is its own thread root, and an observation's page discussion is the conversation whose `page_thread_id` names it.
  A thread the id map named with an id other than its root message keeps that id in the root's `messages.legacy_thread_id`, and `thread_homes` gives `coalesce(legacy_thread_id, id)`; a root in a private chat (an answer thread of a run in a chat) is a root only through that marker, never by its shape.
  A page discussion has no root message, so its root state comes from its conversation.
  The old conversation tables are dropped in 00117, and `TestNothingReadsOrWritesTheDroppedConversationTables` keeps queries, Go raw SQL and later migrations off them.
- A thread's `updated_at` is the latest of when it started, was last replied to and was resolved.

## Who reads and writes

- A private chat belongs to its owner, a person or a service account's agent row.
  Only the owner reads it as theirs and posts in it; an Admin reads it read only (`read_only`), and anyone else, an archived chat or an unknown id gets `not_found` (`readableChat`, `TestAChatHoldsItsOwnersTurnsAndIsReadOnlyToAdmins`).
  An Admin who posts, queues a turn or archives gets 403 `chat_read_only` (`chatRefusal`, `queuedForbidden`, `TestAPostInAPrivateChatIsATurnForItsResponder`).
- Every read of a private chat goes through `ChatGate`, which `revisions.Service.Chat` implements, so a chat view is recorded and a caller without the gate gets `ErrChatsUnreadable` (`TestChatMessagesNeedAChatGate`, `TestAPrivateChatNeedsAChatGateToBeCarded`).
- A shared chat is read and written with the access of its subject, never its own: `scopeOf` asks the dashboard's, annotation's, observation's or proposal's `Access` method, and a subject the caller cannot view is the same `not_found` as an unknown one (`TestAHiddenTargetAnswersTheSame404AsAnUnknownOne`).
  A viewer reads and cannot write (`TestAViewerReadsThreadsButCannotWriteInThem`); writing needs Comment on the subject (`writableThread`).
- A saved agent's chat is read through the saved agent's own read (`ReadAgentChatsWith`), and a top-level question in it needs the agent's ownership, Admin, or read access to its observation (`TestAQuestionInASavedAgentsChatNeedsAccessToItsObservation`).
- A private chat's owner sets its responder with `PUT /chats/{id}/responder` (`SetChatResponder`), an agent `agentsview.Handler.MayChoose` allows for `private_responder` (`mayChooseResponder`, the one check, plus the A2A gate); a pick in a shared chat is checked for `comment_agent`, which leaves service accounts out; a shared chat has none to set (`TestOnlyAPrivateChatsOwnerChoosesItsResponderAmongTheAgentsTheyMayChoose`, `TestASharedChatHasNoResponderToSet`).
  A post's `agent` wins over the chat's responder: in a shared chat it is added as a mention of that agent, in a private chat a connected, service-account or A2A agent gets a run it alone claims (`assigneeOf`, `revisions.StartRequest.Assignee`), a saved agent is a run of the built-in agent (`revisions.WithPickedAgent`: the writer's access, billed to Observer, never to the saved agent's budget) that names the agent only in its input `agent_id`: `run_agents` reads it to name the agent in the chat and digests, `transcript` reads its definition from it, and `runs.agent_id` stays Observer's, so no count, budget or list of the saved agent holds the pick (`TestASavedAgentPickedForAMessageOrSetAsResponderAnswersAsTheWriterAndIsBilledToObserver`), and a saved agent picked in a shared chat or mentioned in a comment is a mention of its row (`mentionSaved`, `agent:<id>` token, checked with `MayChoose` for `comment_agent`) that starts the same picked run and is the thread's sticky agent (`thread_roots.agent_kind` `saved`) (`TestASavedAgentMentionedInACommentThreadAnswersAsTheWriterIsBilledToObserverAndStaysTheThreadsAgent`, `TestASavedAgentPickedInASharedChatOrMentionedInAPageDiscussionIsAskedAsTheWriter`, `TestASavedAgentTheWriterMayNotRunOrThatIsPausedIsRefusedInASharedChat`), and with the built-in agent off and no outside agent the message is stored with no run, announced like any chat message, checked for Comment on the chat's subject, and refused with `field_not_allowed` when it carries `kind`, `model` or `effort` (`postWithoutRun`, `run_refusal` `no_responder`, `delivery` `no_run`) (`TestAMessageToAPrivateChatWithNoAgentToAnswerIsStoredWithoutARun`, `TestAnAgentPickInASharedChatAsksThatAgentAsIfTheBodyMentionedIt`, `TestAnOutsideAgentAsResponderOrPickGetsAClaimableRunInAPrivateChat`); a stored responder that `MayChoose` no longer allows refuses the post with `responder_not_allowed` (`TestAStoredResponderThatIsNoLongerChoosableRefusesAPostUntilAnotherIsPicked`).
- `POST /observe` takes the same `agent` through `Service.ChooseResponder` (`revisions.Responders`): the same `MayChoose` check and `responderRun`, and a new chat takes the agent as its responder inside `takeChat`'s transaction (a turn from `/observe` always lands in a private chat, so `private_responder` is the purpose and a shared chat never gets a responder) (`TestAnAgentPickOnANewObserveRequestAssignsItAndMakesItTheNewChatsResponder`).
- A chat's messages carry their reactions, and a thread digest read through the chat lists its first five distinct authors, people and agents, in the order each first wrote (`ListThreadParticipants`, `TestAChatMessageCarriesItsReactionsAndItsThreadsFirstFiveAuthors`).
- A message is edited only by its author (`ErrNotAuthor`, `TestOnlyTheAuthorEditsAMessageAndAnUnchangedBodyWritesNothing`).
- A message is deleted by its author or by someone who manages its folder; a thread's starter can delete the thread only until someone else replies, and only a folder's manager deletes an agent's reply (`TestAStarterDeletesTheirThreadUntilSomeoneElseRepliesAndAManagerDeletesAnything`).
- `ThreadMachine` (`machine.go`, the source of `docs/reference/states.md`) says who moves a thread: Comment opens, replies and reopens; the starter, an editor or the system resolves; a page discussion is never resolved (`TestOnlyTheStarterOrAnEditorResolvesAndAnyCommenterReopens`).

## Lock order

- `subject.Lock` is the only locker, always in one order: the owning dashboard row `FOR KEY SHARE`, the subject row (`FOR KEY SHARE`, or `FOR UPDATE` for an observation a run is written on), the conversation `FOR NO KEY UPDATE`, then the thread's root message `FOR NO KEY UPDATE` (for an observation's page discussion, which has no root, its conversation), so a delete never deadlocks with a write.
  `SetStatus` takes the root lock before it writes the root message, as the message writers do.
  `TestLocksTakeSubjectThenChatThenThread` pins the order and `TestOnlyTheLockOrderTakesConversationLocks` keeps every other package from taking these locks; `subject` imports only `internal/db/dbsqlc`.
- `subject.Mode` picks the subject lock: `Shared`, `Run` for an observation a run writes, and `SkipLocked` for `RunEnded`, which gives up on a locked or gone subject (`ErrUnavailable`) instead of waiting for it (`TestALockedReplySubjectIsSkippedAndAGoneOneIsReported`, `TestALockThatFailsForAnyOtherReasonKeepsItsCause`).
- A chat is one `conversations` row, so `TouchChat`, `SetChatScope` and `UpdateRunListFields` write only it, and the chat writers need no lock order among themselves.
  `TestATurnOnAChatNeverDeadlocksWithAnotherWriterOfThatChat` runs them against a chat turn.

## Writes

- Message bodies never enter an event's `data`.
- Every thread write goes through `writeMessage` and its siblings in `messages.go`, which write `messages` and the shared `conversations` row; mentions are written only to `refs.mentions` (`SetMessageMentions`).
- Message reads (`ReadThreadMessages`, mentions, quotes, transcripts, locks) come from `messages`, `refs` and `message_thread_id()`, which names the old thread id of a root, a reply or a page-thread message; a read of one thread's messages lists them through `thread_message_ids()`, which returns the same set through the thread, message and conversation indexes and expects at most one page thread per conversation; `run_refusal` is in `refs.run_refusal`.
- Thread-root reads (`GetThread`, status, agent, the thread a message is in) come from the `thread_roots` view over `thread_homes`, the root message and its conversation; the resolver's origin is in the root's `refs.resolution`.
  An A2A agent's thread keeps `{"kind":"a2a","id":...}` in the root's `refs.agent`, or in `conversations.responder_ref` for a page discussion, so a thread whose agent row was deleted still answers `agent_unavailable` (`SetThreadRootAgent`, `writeResponder`).
- An old thread on an answer (`finding_id`) has no dashboard, observation or proposal in `thread_roots`, as in `threads`, so no list shows it and no one reads or writes it; an annotation thread keeps the annotation's access.
  A root's `block_id` reads as null once its block is removed, and an agent whose grant or service account is gone reads as a grant with no id, which answers `agent_unavailable`.
- A mention of a service account or connected agent gives it an agent row (`revisions.AgentOf`) inside the message's transaction, after the conversation locks, so `refs.mentions` carries its id; a mention whose agent has lost its grant or service account reads as no mention.
- A new chat is opened through `revisions.Conversations.OpenChat`: `Runs.OpenChat` gives a service-account owner its agent row and inserts the chat's `conversations` row (`chatopen.go`); the other chat writers (`TouchChat`, scope, title, archive, subject dashboard) update that row only, and `chats` and `chat_queued_turns` are dropped.
- Every chat read (the list, a chat, its owner, subject, scope and archive checks) comes from `chat_rows`, which reads the private `conversations` row: a person's pin and archive from `person_state`, a service account's owner through its agent row and its pin and archive from the conversation's own `pinned_at` and `archived_at`, which only a chat an agent owns sets, and `last_turn_at` from `last_message_at`.
  A chat whose service account is deleted is in no one's list; a subject dashboard is set only while the chat has no dashboard, observation, proposal or agent, checked on the row being updated so a second attach after a lock wait does nothing.
- The chat list (`ListChats`, `CountChats`) is `chat_rows` plus the shared conversations whose subject folder the reader can see and where the reader wrote a `sent` message, was mentioned in `refs.mentions` or requested a run; a shared chat reads no further than the list, because `GET /chats/{id}` and the messages route still serve private chats only.
  `POST /chats` opens a private chat through `Service.OpenChat` in `revisions`: it locks the subject, checks it with `ChatSubjectViewable` over the same visible folders, and writes `chat.create`; a proposal or saved agent subject sits in `conversations.proposal_id` or `agent_id` with no `chats` column.
- A health repair never opens a private chat: `repairs.Batch` opens the dashboard's shared conversation through `subject.OpenShared` (a lost race on `conversations_shared_subject_key` reads the winner's row), locks it in `subject.Lock`'s order, and starts the run with `revisions.WithPost` as a `system` thread in it, in the same transaction; a skipped dashboard rolls that back.
  Any other run started without a chat opens a private Home chat for whoever it runs as, the person or the service account's agent row.
- `client_id` is unique per author: a resend is `ON CONFLICT DO NOTHING`, re-reads the stored message with `replayed`, and starts nothing.
- A thread's read mark is a `person_state` row of kind `read` on its root message, or on the conversation for an observation's page discussion, found through `thread_homes`.
- An observation has one page thread, named once by `SetConversationPageThread` under the conversation's row lock; `Asks.OpenThread` turns a lost race for it into a reply.
- Deleting a dashboard, observation or saved agent calls `subject.Deleting` first, in its transaction, which deletes the subject's shared conversations (a dashboard's proposals' too) with their messages, reactions and read marks, as v0.1.7 deleted their threads; private chats about the subject stay with the subject unlinked.
  An annotation's threads live in a conversation that stays, so `DeletingAnnotation` and `Done` delete only their messages and read marks.

## Cards

- `chat` (a conversation id) and `thread` (a top-level, sent message that is a thread root, `GetThreadCard` over `card_threads`) are read straight from `conversations` and `messages`, never through `threads` or `chats`.
- A private chat is read through the `ChatGate` (so an Admin reads another person's chat read only, and the read is audited as a chat view); a shared chat through its subject's `Access` (`subjectOf`), and a saved agent's through `ReadAgentChatsWith`, which `internal/app` wires to the saved agent's own read.
- A thread is read as its chat, and its `State` actions come from `ThreadMachine` with the caller's abilities on the subject.
- A card carries the subject's folder, so the restricted-titles rule in `internal/objects` applies to a chat or thread in an Admins-only folder.

## Posting

- `POST /chats/{id}/messages`, the MCP tool `post_message` and `observe chats post` are one call, `Asks.Post` (`post.go`, `post_http.go`), audited as `message.post`; the thread routes (`POST /threads`, `POST /threads/{thread_id}/messages`) are `Asks.OpenThread` and `Asks.Reply` and take the same `to`, mentions and `client_id`.
- `Post` finds the chat from `chat_id`, or from `thread_id` alone through `GetMessagePlace`, and answers `not_found` for an unknown chat or message (`TestAPostByThreadAloneFindsItsChat`).
- A private chat's post is its next turn: `postPrivate` refuses `block_id` and `reply_to_id` with `field_not_allowed`, hands the chat id and `thread_id` to `revisions.Service.Start`, and the answer carries the `run` or the `run_refusal`.
  `kind` is `ask` or `investigate`, `to` is always `agent`, and a resent `client_id` answers 200 with `replayed` and starts nothing (`TestAPostInAPrivateChatIsATurnForItsResponder`).
- A shared chat's post goes to `postShared`: a saved agent's chat is `postAgentChat` (see Asks), a chat with no dashboard, observation or proposal (Home) answers 422 `chat_not_postable`, and `kind` is `field_not_allowed` there.
  Without `thread_id` it is `OpenThread` on the chat's subject, with one it is `Reply` (`TestAPostInASharedChatOpensOrRepliesToOneOfItsThreads`).
- `thread_id` takes the root message or any message of the thread: `GetThreadRootInChat` resolves it to the root inside this chat's conversation from `messages`, and the answer's `thread_id` is always the root.
  An id that is not a message of one of this chat's threads is 422 `invalid_thread`; the old `reply_to_comment` reaches the same code through `commentIDAsThreadID` (`renamed.go`, `TestTheOldNamesOfTheThreadToolsAnswerLikeTheNewOnes`).
- `model`, `effort` and `context` are checked before anything is written (`withChoice`), so a refused choice leaves no message (`model_not_allowed` in `TestAPostByThreadAloneFindsItsChat`).
- Reading is the other half: `ChatMessages` lists a chat newest first with each thread's reply count and digest (`TestAChatReadsAsItsMessagesNewestFirstWithEachThreadsCount`), and `ThreadMessages` lists one thread oldest first by its id, the root message's id or any of its messages' ids (`TestAThreadIsReadAsItsOwnMessagesOldestFirst`).
  Both page by a time cursor, and `ThreadMessages` keeps each message's reactions on the page (`presentPage`).
- `post_message` is left out of runs with the other thread tools (`reasonComments`).

## Mentions and responders

- A message holds at most `MaxMentions` (20) mentions, a repeated one counted each time (`too_many_mentions`, `TestBadInputIsRefusedBeforeAnythingIsWritten`); `@observe` and `@observer` name the built-in agent, `@[Name](grant:id)` a person's connected agent, `@[Name](service_account:id)` a service account and `@[Name](agent:id)` any agent row (`ParseMentions`).
- `recipientOf` is the one rule for who a message asks, and `spec/examples/threads/recipient-cases.json` is its table (`TestTheRecipientRuleMatchesTheSharedCases`): more than one agent is `too_many_agents`, even beside `to` everyone; `to` everyone asks no one and turns a thread's agent off; one mentioned agent is asked and becomes the thread's agent; `to` agent asks the thread's agent, else the built-in one; a message with only people mentioned asks no one; with none, a thread's agent that is on is asked again.
  The same agent mentioned twice is one agent.
- A thread follows an agent until a message goes to everyone (`TestAMentionStartsARunAndTheThreadFollowsItsAgentUntilAMessageGoesToEveryone`), and only `AgentMachine` moves that (`TestOnlyTheThreadAgentMachineMovesTheThreadsAgent`).
- A mention is cut from the prompt only where it is a whole handle (`TestAMentionIsCutFromThePromptOnlyWhereItIsAWholeHandle`), and mentions list agents first, then by name (`TestMentionsSortAgentsFirstThenByName`).
- A person asks only their own connected agent, and a service account is asked only while it takes runs (`TestAPersonAsksOnlyTheirOwnConnectedAgent`, `TestAServiceAccountIsAskedOnlyWhileItTakesRuns`).
- The code writes `conversations.responder_id` only for an observation's page discussion, as the agent its top level follows (`writeResponder`, `TestAnObservationsPageDiscussionAnswersThroughItsResponderAndIsNeverResolved`).
- An `agent:` token is read as the row's own kind by `mentionOfAgentRow` (Observer, a grant, a service account, an A2A agent or a saved agent), so a stored mention never carries the row and `@observer` and the Observer's row are one agent; any other row, a deleted one included, is 422 `invalid_mention` (`TestAnAgentTokenReadsAnyAgentRowAsItsOwnKindOrRefusesIt`, `TestAMentionedA2AAgentCannotBeDeletedUntilTheMentionCommits`, `TestAnA2AAgentDeletedBeforeItsMentionIsRecordedIsAnInvalidMention`).
- An A2A agent (an agent row with protocol `a2a`, thread agent kind `a2a`) is mentionable only while `A2AAgents.MayRunA2A` says the author may run it (an Admin today), which `internal/app` wires through `Service.A2AAgentsWith`; without it, or for anyone else, the mention is `invalid_mention`; its row is read `FOR KEY SHARE` (`LockMentionableAgentRow`, only where a mention is recorded) so a delete of the agent waits for the message's transaction, as the old foreign key did (`mentionableA2A`, `TestAnA2AAgentIsMentionedByItsRowAndTakesTheRunWhileItMayRun`).
  Its run starts under the agent's own scope, `A2ARunScope`; a paused or unreachable agent still has the message saved but answers `agent_unavailable` with no run (`withA2AScope`, `startRefusal`, `TestAPostInASharedChatRecordsAndAsksAnA2AAgentByItsRow`).
- An A2A agent follows the thread like any other, and is the responder of an observation's page discussion (`writeResponder`); a later reply from someone who may not run it leaves it the thread's agent and answers `agent_not_yours` with no run (`a2aReach`, `TestAPlainReplyFromSomeoneWhoMayNotRunTheA2AAgentLeavesItTheThreadsAgent`).
  The recipient rule counts an A2A agent as an agent, so it never mixes with another in one message (`TestAResolvedA2AMentionAsksThatAgentWithoutTheBuiltInAgent`); `/threads/mentionable` still lists only people.
  Deleting an A2A agent deletes its mention rows, and a mention written while it is deleted is `invalid_mention`.
- A mention run is placed where its asking message is (`placeOfAsk`): `conversation_id`, `message_id` and `thread_id` come from the message, the thread being the root, or the message itself in an observation's page discussion (`TestAnEndedMentionRunLeavesOneRunMessageAndItsThreadStaysResolved`).
- Where the run answers is `place.For`, never decided by the caller: a run in a thread stays in it (a `thread_id` of another chat is `ErrThreadElsewhere`); a plain ask by a person, or by a mention in a private chat, answers inline with no thread; an investigation, a build, a revise, an apply, a mention in a shared chat, and every system, agent and A2A run answer in a new thread rooted at the message (`place/place_test.go` `TestFor`, `TestInline`).

## Asks

- A top-level message in a saved agent's shared chat (`postAgentChat`) is an inline Ask by Observer as the writer: `revisions.Start` with `PostMessage` writes the message, the run answers inline with no thread (`place.For`), `agent_id` stays empty so it counts against Observer, and `transcript` takes layer 1 from the chat's agent (`definingAgent`).
  The writer needs to own the agent, be an Admin or read the agent's observation; `to` everyone and replies in the agent's threads are refused.
- `Asks` is the one place a message asks an agent, and `recipientOf` (`recipient.go`, checked against `spec/examples/threads/recipient-cases.json`) decides who is asked.
- An ask runs `revisions.CheckRun` before the transaction and re-decides on the locked thread inside it.
- The thread's agent moves only through `AgentMachine` (`agent_machine.go`).
- An observation's page thread is its conversation's top level (`isTopLevel`): its agent is also the conversation's `responder_id` (`writeResponder`), it is never off (a send to everyone clears it), and it is never resolved (`ErrTopLevel`, 409).
- The run is enqueued in the message's transaction; only `too_many_runs` leaves the message committed, and any other enqueue error rolls it back.
- A refused ask stores its `run_refusal` on the message row, so a resend answers it again.
- A thread agent no longer mentionable is cleared and answers `agent_unavailable`; someone else's live grant answers `agent_not_yours`.
- `to` defaults to the recipient rule over HTTP and to `everyone` over MCP and the CLI.
- Only an `@observer` (`builtin`) ask needs the model provider.
- A message's `model` and `effort` are checked by `revisions.WithRequestedChoice` in the handler before anything is written, and only a built-in run records it.
- A message's `context` is checked by `revisions.WithRequestedContext` in the same handler step and recorded on the run it starts, never parsed from the text.
- `revisions.SharedPrivately` (a chat ask that is not an investigation, or a private investigation) is the one rule for which runs a thread reader's run read takes, for threads an earlier share opened.
- `Runs` is the `revisions.Conversations` hook: `RunEnded` posts the reply, `RetryReplies` returns the runs whose reply is owed (paged by a cursor kept in memory) and `AbandonReplies` gives up on those past `revisions.ReplyRetryFor`.
- `ReadablePerson` and `ReadableAgent` (`contextrefs.go`) are how `revisions` resolves a `person` or `agent` context reference by the same rules as a mention: the person must view the thread's target, the agent follows the grant and service account rules above.
- A grant mention must be the author's live connected agent, and a service account must take runs (`recordMentions`); a key author may not mention a grant.

## Reactions

- A reaction is one canonical emoji (`CanonicalEmoji`) per actor on one message, at most 20 different emoji a message; it starts no run, writes no audit row and notifies nobody, and a dashboard thread's reaction sends `comment.updated` with the actor's principal as author.
- A person reacts as themselves where they read the thread; in a chat only the owner or an Admin, and only while the chat is open.
- A service-account key or a connected agent reacts as its own agent row (`revisions.AgentOf`), never as the person it acts for.
- A run reacts as its own agent (the run's agent, or the workspace's built-in one) only on a message of the run's own conversation (`outside_run` otherwise), and with no message id on the message that asked it; `runsession` keeps its limit.
- A message of a saved agent's conversation (`subject_kind` `agent`) is reacted to by whoever can view the agent (its owner, an Admin and whoever views its observation), the readers `studio` gives the agent's Runs tab.

## Run replies

- `Runs.AgentAsked` writes the question of an A2A agent in the run's thread of its saved agent's chat, authored by the agent, with a `client_id` of the run and its claim epoch so one park writes one question.
  A reply in that thread goes through `Asks.Post` (`answerAgent`): one transaction locks the parked run, checks the replier may run the agent, writes the reply and queues the run again; anything else in a run thread is still refused `chat_not_postable`.
- `Runs.RunEnded` is the one answer to a terminal run: a run asked in a thread posts one server-written reply there and never resolves it; a run placed in a thread (`runs.conversation_id` and `thread_id`) without a `thread_message_id` writes only a `run` message in `messages` (`placedrun.go`), and every placed run gets the thread's digest; other runs answer nowhere.
- The digest is `digest.Build` over plain facts read in `digestFacts`: the root's text and `refs.objects`, the run's state and result kind, the saved answer's title and `root_cause_summary` or the proposal title, and links; it is written to the root's `messages.digest` (`writeDigest`, `SetMessageDigest`), and `SyncThreadRoot` moves its `resolved` flag with the thread when it is resolved or reopened (`TestResolvingAndReopeningAThreadKeepsItsDigestInStep`).
  An answer kept with Admins gives an empty answer in the digest wherever it is read, because the digest is stored on a shared row; model text never enters it (`TestADigestHoldsOnlyWhatTheRunSavedAndNeverModelText`).
  A run placed under a message that is no thread root still leaves its one `run` message in `messages` and the digest (`TestARunPlacedUnderAMessageOnlyThreadLeavesOneRunMessageAndTheDigest`).
- Compose the reply in `runreply.go` from the run row, the proposal title and fixed strings, never from model text.
- `InsertRunReplyMessage` is a no-op when the run already replied, and never reopens a resolved thread.
- `messageOf` exposes `run_id` on the author only for the built-in agent.
- `RunEnded` takes the target lock `SKIP LOCKED`, because the finishing run already holds its own request row.
- `Service.List` reads each reply's answer through `ReadAnswersWith` and `revisions.Service.ShowsRunAnswer`, so a reader gets exactly what the run read gives them; never read a reply's answer per message through `GET /observe/{id}`.

## Digests

- A thread's digest is `digest.Digest` (`digest/digest.go`, version `Version`): the root text cut to `MaxText` (200), the run's state and result kind, the answer's title and leading cause or the proposal's title, at most `MaxRefs` (20) refs and links, and whether it is resolved.
  `Build` cuts on a rune boundary, never holds both an answer and a proposal, and shows a restricted answer as an empty one (`TestBuildCutsTheRootOnARuneBoundary`, `TestBuildAnswerVersusProposal`, `TestBuildHidesARestrictedAnswer`, `TestBuildCapsRefsAndLinks`, `TestDigestStaysSmall`).
- `Digest.Line` is the one-line form that cards and transcripts print (`TestLineSaysWhatTheThreadHoldsOnOneLine`); a card, a chat's thread list and `transcript` read `messages.digest` and, when it is empty or another version, fall back to the root's text cut to `MaxText`, the first line in a card (`digestLine`, `threadSummary`, `transcript/siblings.go`).
- `RunEnded` writes `messages.digest` for every run placed in a thread (`writeDigest`, see Run replies); a thread's `thread.digest` event goes out when a message is placed in it.

## Chats, queued turns and pins

- A chat's list, title, owner, scope, pin and archive come from `chat_rows`; the owner's pin and archive are `person_state` rows, a service account's are `pinned_at` and `archived_at` on the conversation, and an archived chat answers `not_found` to every read and write (`readableChat`, `TestAChatHoldsItsOwnersTurnsAndIsReadOnlyToAdmins`).
- A chat's state is `active`: its card offers no action, and archiving deletes its queued turn (`chatObjects.State`, `revisions/CLAUDE.md`).
  A thread's state is `open` or `resolved`, and its actions come from `ThreadMachine` with the caller's abilities.
- A chat holds one queued turn and each of its threads one more, `messages` rows of state `queued` (`messages_queued_key`); `PUT /chats/{id}/queued-turn` and `DELETE` take `thread_id`, a thread that is not a top-level message of the chat is 400 `invalid_request` and an idle thread of a busy chat 409 `no_active_turn`.
  The queue's rules (what makes a turn due, the claim, refusal and retry) are in `internal/revisions/CLAUDE.md`; `TestAQueuedTurnInAThreadWaitsForThatThreadAndStartsInIt` and `TestAQueuedTurnOfAChatAndOneOfItsThreadsAreIndependent` pin the thread side.
- Evidence pins belong to the chat and, optionally, to one of its threads (`pins`): `POST /chats/{id}/pins` with `thread_id` pins only a turn of that thread (404 `not_found` otherwise) and `GET /chats/{id}/pins?thread_id=` lists only that thread's (`TestAPinAndTheListTakeAnOptionalThreadOfTheChat`).
  A pin needs evidence of a turn the pinner asked in a chat they own that is not archived (`PinnableEvidence`, `TestAPersonPinsTheirEvidenceAndSeesOnlyPinsTheyMayView`).

## Live events

- A write to a thread on a dashboard sends `comment.*` on the dashboard's stream with the author, ids and panel and no text, under the notify limit (`emitter.live`, `TestCommentEventStaysUnderNotifyLimit`); a thread on any other subject sends none.
- `GET /chats/{id}/events` streams one private chat to its owner and to Admins read only (`events/stream/chat.go`, `revisions.CanReadChat`): `ready`, `chat.message`, `thread.digest`, `resync` after a missed event and a last `closed` with its reason, and every frame carries ids and never text.
  `revisions.notifyPlaced` sends `chat.message` and, for a message in a thread, `thread.digest`, in the transaction that places a run's message (`TestAChatTurnTellsItsChatsStreamAndAThreadTurnAlsoTheThreadsDigest`).
- The broker routes an event with a `chat_id` only to that chat's subscribers (`TestAChatEventReachesOnlyTheSubscribersOfItsChat`, `TestAChatSubscriptionIsResyncedWithItsChatID`).
- Access is checked at open and at every ping, a caller holds at most 20 streams and the process 1000 (`too_many_streams`), and a stream ends `access_lost` when the caller can no longer read the chat (`TestAChatStreamOpensOnlyForAReadableChatWithinItsSlots`, `TestAChatStreamReChecksItsCallerAtEachPing`, `TestOnlyAChatsOwnerOrAnAdminMayStreamIt`).
- A message people write into a shared chat is not published on this stream; it keeps the dashboard stream's `comment.*` events.
