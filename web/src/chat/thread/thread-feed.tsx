import { useQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import { MessageReactions } from "@/comments/message-reactions"
import { MessageText } from "@/comments/message-text"
import { AuthorMark } from "@/components/author-mark"
import { BylineName } from "@/components/byline-name"
import { LoadProblem } from "@/components/load-problem"
import {
  actingLine,
  keyAgentMark,
  markOf,
  observeAgentMark,
} from "@/lib/author"
import { observeRequestQuery, type ObserveRequest } from "@/observe/queries"

import { ChatMessageRow } from "../chat-message-row"
import type { QueuedTurn } from "../queued-turn"
import { clockTime, runKindWord } from "../message-model"
import { RunCard } from "./run-card"
import { queuedLineText, replyRunStatus } from "./thread-model"
import {
  repliesUnreadable,
  type ThreadReply,
  type ThreadState,
} from "./use-thread"

function Separator({ label }: { label: string }) {
  return (
    <div
      role="separator"
      aria-label={label}
      className="mt-4 mb-1.5 flex items-center gap-3 text-xs text-muted-foreground"
    >
      <span aria-hidden="true" className="h-px flex-1 bg-border" />
      {label}
      <span aria-hidden="true" className="h-px flex-1 bg-border" />
    </div>
  )
}

function RunRow({
  runId,
  kind,
  onCite,
  onRerun,
}: {
  runId: string
  kind: string | undefined
  onCite: (evidenceId: string) => void
  onRerun: (next: ObserveRequest) => void
}) {
  const request = useQuery({
    ...observeRequestQuery(runId),
    retry: false,
  }).data
  if (request === undefined) return null
  const name = request.assigned_to?.name ?? "Observer"
  const at = clockTime(request.started_at ?? request.created_at)
  const word = runKindWord(kind ?? request.kind)
  return (
    <article
      aria-label={`${name}, ${at}`}
      className="-mx-3 flex gap-2.5 rounded-card px-3 py-2.5"
    >
      <div className="pt-px">
        <AuthorMark
          mark={
            request.assigned_to === null ? observeAgentMark : keyAgentMark(name)
          }
        />
      </div>
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <span className="text-13 font-semibold">{name}</span>
          {word === null ? null : (
            <span className="text-xs text-muted-foreground">{word}</span>
          )}
          <time
            dateTime={request.started_at ?? request.created_at}
            className="text-xs text-muted-foreground"
          >
            {at}
          </time>
        </div>
        <RunCard runId={runId} onCite={onCite} onRerun={onRerun} />
      </div>
    </article>
  )
}

function Reply({
  message,
  queryKey,
}: {
  message: ThreadReply
  queryKey: readonly unknown[]
}) {
  const status = replyRunStatus(message)
  return (
    <article
      aria-label={`${message.actor.label}, ${clockTime(message.created_at)}`}
      className="-mx-3 flex gap-2.5 rounded-card px-3 py-2.5"
    >
      <div className="pt-px">
        <AuthorMark mark={markOf(message.actor)} />
      </div>
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <BylineName
            name={message.actor.label}
            acting={actingLine(message.actor)}
            className="text-13 font-semibold"
          />
          <time
            dateTime={message.created_at}
            className="text-xs text-muted-foreground"
          >
            {clockTime(message.created_at)}
          </time>
        </div>
        <MessageText
          message={message}
          people={[]}
          target={null}
          queryKey={queryKey}
        />
        {message.reactions.length === 0 ? null : (
          <div className="mt-1.5">
            <MessageReactions
              messageId={message.id}
              reactions={message.reactions}
              queryKey={queryKey}
            />
          </div>
        )}
        {status === null ? null : (
          <p role="status" className="mt-1 text-13 text-muted-foreground">
            {status === "queued" ? queuedLineText : "Working"}
          </p>
        )}
      </div>
    </article>
  )
}

export function QueuedLine({ followUp }: { followUp: QueuedTurn }) {
  return (
    <>
      <article className="-mx-3 rounded-card px-3 py-2.5 text-sm leading-[1.55] whitespace-pre-wrap">
        {followUp.prompt}
      </article>
      <p
        role="status"
        className="flex items-center gap-2 py-1.5 text-13 text-muted-foreground"
      >
        <span>{queuedLineText}</span>
        <time
          dateTime={followUp.created_at}
          className="ml-auto text-xs text-muted-foreground"
        >
          {clockTime(followUp.created_at)}
        </time>
      </p>
    </>
  )
}

export function ThreadFeed({
  chatId,
  threadId,
  state,
  queued,
  onCite,
  onRerun,
}: {
  chatId: string
  threadId: string
  state: ThreadState
  queued: QueuedTurn | null
  onCite: (evidenceId: string) => void
  onRerun: (next: ObserveRequest) => void
}) {
  const { root, runId, posted, replies } = state
  if (root === undefined) return null
  const queryKey = chatKeys.thread(chatId, threadId)
  return (
    <div className="flex flex-col">
      <ChatMessageRow
        chatId={chatId}
        message={root}
        highlighted={false}
        inThread
      />
      {runId === null ? null : (
        <RunRow
          runId={runId}
          kind={root.run?.kind}
          onCite={onCite}
          onRerun={onRerun}
        />
      )}
      {repliesUnreadable(replies) ? (
        <LoadProblem
          title="Could not load the replies"
          detail={loadProblemText(replies.error)}
          retrying={replies.isFetching}
          onRetry={() => void replies.refetch()}
        />
      ) : null}
      {posted.length === 0 ? null : (
        <Separator
          label={`${posted.length} ${posted.length === 1 ? "reply" : "replies"}`}
        />
      )}
      {posted.map((message) => (
        <Reply key={message.id} message={message} queryKey={queryKey} />
      ))}
      {queued === null ? null : <QueuedLine followUp={queued} />}
    </div>
  )
}
