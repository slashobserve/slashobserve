# Conversations

`Service` is the one writer of `threads`, `thread_messages` and `thread_mentions`; it takes access from the target packages' `Access` methods.

## Writes

- Message bodies never enter an event's `data`.
- `subject.Lock` is the only locker, always in one order: the owning dashboard row `FOR KEY SHARE`, the subject row (`FOR KEY SHARE`, or `FOR UPDATE` for an observation a run is written on), the conversation `FOR NO KEY UPDATE`, then the thread's root message `FOR NO KEY UPDATE` (for an observation's page discussion, which has no root, its conversation), so a delete never deadlocks with a write.
  `SetStatus` takes the root lock before it writes `threads` or the root message, as the message writers do.
  `TestLocksTakeSubjectThenChatThenThread` pins the order and `TestOnlyTheLockOrderTakesConversationLocks` keeps every other package from taking these locks; `subject` imports only `internal/db/dbsqlc`.
- Every thread write goes through `writeMessage` and its siblings in `messages.go`, which write `messages` and the shared `conversations` row first, then `mirror.go` writes the old `threads`, `thread_messages` and `thread_mentions` rows with the same ids; `TestOnlyTheMirrorWritesTheOldTables` keeps `mirror.go` the only writer of those rows and of a new `chats` row and `conversation_mirror_problems()` (run by `dbtest.RequireMirrorAgrees` after every contract test) names any disagreement.
- Message reads (`ReadThreadMessages`, mentions, quotes, transcripts, locks) come from `messages`, `refs` and `message_thread_id()`, which names the old thread id of a root, a reply or a page-thread message; a read of one thread's messages lists them through `thread_message_ids()`, which returns the same set through the thread, message and conversation indexes and expects at most one page thread per conversation; `run_refusal` is in `refs.run_refusal`.
- Thread-root reads (`GetThread`, status, agent, the thread a message is in) come from the `thread_roots` view over `thread_id_map`, the root message and its conversation; the resolver's origin is in the root's `refs.resolution`, and `conversation_mirror_problems()` names any thread whose `threads` row reads differently.
- An old thread on an answer (`finding_id`) has no dashboard, observation or proposal in `thread_roots`, as in `threads`, so no list shows it and no one reads or writes it; an annotation thread keeps the annotation's access.
  A root's `block_id` reads as null once its block is removed, and an agent whose grant or service account is gone reads as a grant with no id, which answers `agent_unavailable`.
- A mention of a service account or connected agent gives it an agent row (`revisions.AgentOf`) inside the message's transaction, after the conversation locks, so `refs.mentions` carries its id; a mention whose agent has lost its grant or service account reads as no mention.
- A new chat is opened through `revisions.Conversations.OpenChat`: `Runs.OpenChat` gives a service-account owner its agent row, inserts the chat's `conversations` row and `mirror.go` writes the `chats` row; the other chat writers (`TouchChat`, scope, title, archive, subject dashboard) still write both tables in one statement, each taking `chats` before `conversations`.
- Every chat read (the list, a chat, its owner, subject, scope and archive checks) comes from `chat_rows`, which reads the private `conversations` row: a person's pin and archive from `person_state`, a service account's owner through its agent row and its pin and archive from the conversation's own `pinned_at` and `archived_at`, which only a chat an agent owns sets, and `last_turn_at` from `last_message_at`.
  A chat whose service account is deleted is in no one's list; a subject dashboard is set only while both rows have no dashboard and no observation, checked on the rows being updated so a second attach after a lock wait does nothing.
  `dbtest.RequireMirrorAgrees` also names any `chats` row that reads differently from its `chat_rows` row.
- A chat's `chats` row comes before its `conversations` row: `TouchChat`, `SetChatScope` and `UpdateRunListFields` all update chats first, and `takeChat` never takes the conversation lock before `TouchChat` does, because a chat turn and a title or scope edit would deadlock.
  `TestATurnOnAChatNeverDeadlocksWithAnotherWriterOfThatChat` runs them against each other; the one order for chats moves into `subject.Lock` when chats move onto conversations.
- A health repair never opens a private chat: `repairs.Batch` opens the dashboard's shared conversation through `subject.OpenShared` (a lost race on `conversations_shared_subject_key` reads the winner's row), locks it in `subject.Lock`'s order, and starts the run with `revisions.WithPost` as a `system` thread in it, in the same transaction; a skipped dashboard rolls that back.
  Any other run started without a chat opens a private Home chat for whoever it runs as, the person or the service account's agent row.
- `client_id` is unique per author: a resend is `ON CONFLICT DO NOTHING`, re-reads the stored message with `replayed`, and starts nothing.
- A thread's read mark is a `person_state` row of kind `read` on its root message, or on the conversation for an observation's page discussion, found through `thread_id_map`; `thread_reads` is no longer written.
- An observation has one page thread (`threads_observation_page_idx`); `Asks.Open` turns a lost race for it into a reply.
- Deleting a dashboard, observation or saved agent calls `subject.Deleting` first, in its transaction, which deletes the subject's shared conversations (a dashboard's proposals' too) with their messages, reactions and read marks, as v0.1.7 deleted their threads; private chats about the subject stay with the subject unlinked.
  An annotation's threads live in a conversation that stays, so `DeletingAnnotation` and `Done` delete only their messages and read marks.

## Cards

- `chat` (a conversation id) and `thread` (a thread root's message id, the one `IsThreadRootOf` accepts) are read straight from `conversations` and `messages`, never through `threads` or `chats`.
- A private chat is read through the `ChatGate` (so an Admin reads another person's chat read only, and the read is audited as a chat view); a shared chat through its subject's `Access` (`subjectOf`), and a saved agent's through `ReadAgentChatsWith`, which `internal/app` wires to the saved agent's own read.
- A thread is read as its chat, and its `State` actions come from `ThreadMachine` with the caller's abilities on the subject.
- A card carries the subject's folder, so the restricted-titles rule in `internal/objects` applies to a chat or thread in an Admins-only folder.

## Asks

- A top-level message in a saved agent's shared chat (`postAgentChat`) is an inline Ask by Observer as the writer: `revisions.Start` with `PostMessage` writes the message, the run answers inline with no thread (`place.For`), `agent_id` stays empty so it counts against Observer, and `transcript` takes layer 1 from the chat's agent (`definingAgent`).
  The writer needs to own the agent, be an Admin or read the agent's observation; `to` everyone and replies in the agent's threads are refused.
- `Asks` is the one place a message asks an agent, and `recipientOf` (`recipient.go`, checked against `spec/examples/threads/recipient-cases.json`) decides who is asked.
- An ask runs `revisions.CheckRun` before the transaction and re-decides on the locked thread inside it.
- The thread's agent moves only through `AgentMachine` (`agent_machine.go`).
- An observation's page thread is its conversation's top level (`isTopLevel`): its agent is also the conversation's `responder_id` (`writeResponder`), it is never off (a send to everyone clears it), and it is never resolved (`ErrTopLevel`, 409); `conversation_mirror_problems()` checks both.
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
- `@[Name](agent:<id>)` names any `agents` row: `recordMentions` turns it into the mention of the row's own kind (Observer, a grant, a service account or an A2A agent) and refuses every other row, so a stored mention never carries `agent_row`. The recipient rule reads the mentions after that step, so `@observer` and the Observer's row, or a grant and its row, are one agent.
  An A2A agent (`thread_mentions.a2a_agent_id`, thread agent kind `a2a`) is mentionable only while `A2AAgents.MayRunA2A` says the author may run it, and its run starts under the agent's `AgentScope` from `A2ARunScope`, which is also what refuses a paused or unreachable agent with `agent_unavailable`.

## Reactions

- A reaction is one canonical emoji (`CanonicalEmoji`) per actor on one message, at most 20 different emoji a message; it starts no run, writes no audit row and notifies nobody, and a dashboard thread's reaction sends `comment.updated` with the actor's principal as author.
- A person reacts as themselves where they read the thread; in a chat only the owner or an Admin, and only while the chat is open.
- A service-account key or a connected agent reacts as its own agent row (`revisions.AgentOf`), never as the person it acts for.
- A run reacts as its own agent (the run's agent, or the workspace's built-in one) only on a message of the run's own conversation (`outside_run` otherwise), and with no message id on the message that asked it; `runsession` keeps its limit.
- A message of a saved agent's conversation (`subject_kind` `agent`) is reacted to by whoever can view the agent (its owner, an Admin and whoever views its observation), the readers `studio` gives the agent's Runs tab.

## Run replies

- `Runs.RunEnded` is the one answer to a terminal run: a run asked in a thread posts one server-written reply there and never resolves it; a run placed in a thread (`runs.conversation_id` and `thread_id`) without a `thread_message_id` writes only a `run` message in `messages` (`placedrun.go`), and every placed run gets the thread's digest; other runs answer nowhere.
- A mention run takes `conversation_id`, `message_id` and `thread_id` from the message that asked (`placeOfAsk`): the thread is the root, or the message itself in an observation's page discussion.
- The digest is `digest.Build` over plain facts read in `digestFacts`: the root's text and `refs.objects`, the run's state and result kind, the saved answer's title and `root_cause_summary` or the proposal title, and links; it is written to the root's `messages.digest`, and `SyncThreadRoot` moves its `resolved` flag with the thread.
  An answer kept with Admins gives an empty answer in the digest wherever it is read, because the digest is stored on a shared row; model text never enters it.
- Compose the reply in `runreply.go` from the run row, the proposal title and fixed strings, never from model text.
- `InsertRunReply` is a no-op when the run already replied, and never reopens a resolved thread.
- `thread_messages.run_failed` marks a failed run's reply, which the inbox leaves out while the run's `run_failed` item stands.
- `messageOf` exposes `run_id` on the author only for the built-in agent.
- `RunEnded` takes the target lock `SKIP LOCKED`, because the finishing run already holds its own request row.
- `Service.List` reads each reply's answer through `ReadAnswersWith` and `revisions.Service.ShowsRunAnswer`, so a reader gets exactly what the run read gives them; never read a reply's answer per message through `GET /observe/{id}`.
