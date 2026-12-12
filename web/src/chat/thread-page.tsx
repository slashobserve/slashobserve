import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon } from "lucide-react"

import { api } from "@/api/client"
import { ApiError, loadProblemText, unwrap } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import { MessageReactions } from "@/comments/message-reactions"
import { MessageText } from "@/comments/message-text"
import { AuthorMark } from "@/components/author-mark"
import { BylineName } from "@/components/byline-name"
import { LoadProblem } from "@/components/load-problem"
import { Skeleton } from "@/components/ui/skeleton"
import { actingLine, markOf } from "@/lib/author"
import { chatLink } from "@/lib/links"

import { ChatMessageRow } from "./chat-message-row"
import { useChatMessages, useLoadUntil } from "./chat-messages"
import { InlineAnswer } from "./inline-answer"
import { clockTime } from "./message-model"

function useReplies(chatId: string, threadId: string) {
  return useQuery({
    queryKey: chatKeys.thread(chatId, threadId),
    queryFn: ({ signal }) =>
      api
        .GET("/threads/{thread_id}/messages", {
          params: { path: { thread_id: threadId } },
          signal,
        })
        .then(unwrap),
    retry: false,
  })
}

export function ThreadPage({
  chatId,
  threadId,
}: {
  chatId: string
  threadId: string
}) {
  const { query, messages } = useChatMessages(chatId)
  const root = messages.find((message) => message.id === threadId)
  useLoadUntil(query, root !== undefined)
  const replies = useReplies(chatId, threadId)
  const queryKey = chatKeys.thread(chatId, threadId)
  const runId = root?.thread?.digest?.run?.id ?? null
  const rootRunId = root?.run?.id ?? null

  if (query.isError && query.data === undefined) {
    return (
      <div className="mx-auto w-full max-w-[820px]">
        <LoadProblem
          title="Could not load this thread"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }

  if (root === undefined) {
    const searching = query.isPending || query.hasNextPage
    return searching ? (
      <div aria-busy="true" className="mx-auto w-full max-w-[820px] pt-4">
        <Skeleton className="h-24 w-full rounded-card" />
      </div>
    ) : (
      <div className="mx-auto w-full max-w-[820px] pt-4 text-sm">
        Thread not found
      </div>
    )
  }

  const posted =
    replies.data?.messages.filter((message) => !message.is_root) ?? []
  const repliesFailed =
    replies.isError &&
    !(replies.error instanceof ApiError && replies.error.status === 404)

  return (
    <div className="mx-auto flex w-full max-w-[820px] flex-col pt-2 pb-6">
      <Link
        {...chatLink(chatId)}
        className="mb-2 inline-flex items-center gap-1.5 self-start rounded-sm text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ArrowLeftIcon aria-hidden="true" className="size-3.5" />
        Back to the chat
      </Link>
      <ChatMessageRow chatId={chatId} message={root} highlighted={false} />
      {runId !== null && runId !== rootRunId ? (
        <div className="ml-[38px]">
          <InlineAnswer runId={runId} body="" onContinue={null} />
        </div>
      ) : null}
      {repliesFailed ? (
        <LoadProblem
          title="Could not load the replies"
          detail={loadProblemText(replies.error)}
          retrying={replies.isFetching}
          onRetry={() => void replies.refetch()}
        />
      ) : null}
      {posted.map((message) => (
        <article
          key={message.id}
          aria-label={`${message.actor.label}, ${clockTime(message.created_at)}`}
          className="flex gap-2.5 py-2.5 pl-[38px]"
        >
          <AuthorMark mark={markOf(message.actor)} />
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
            <MessageReactions
              messageId={message.id}
              reactions={message.reactions}
              queryKey={queryKey}
            />
          </div>
        </article>
      ))}
    </div>
  )
}
