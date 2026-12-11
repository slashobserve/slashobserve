import { useState, type FormEvent, type KeyboardEvent } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"
import { ArrowUpIcon } from "lucide-react"

import { withDayBreaks } from "@/activity/day-label"
import { DayBreakRow, useToday } from "@/activity/timeline-list"
import { loadProblemText, problemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Textarea } from "@/components/ui/textarea"
import { MessageBody } from "@/comments/message-body"
import { markOf } from "@/lib/author"
import { uniqueById } from "@/lib/unique-by-id"

import {
  agentChatQuery,
  useAskInAgentChat,
  type AgentChatMessage,
} from "./queries"
import { Muted } from "./section"

const shownKinds: readonly string[] = ["message", "run"]
const workingStates: readonly string[] = ["queued", "running", "canceling"]
const noMentions: never[] = []

function byCreation(a: AgentChatMessage, b: AgentChatMessage): number {
  return a.created_at === b.created_at
    ? a.id.localeCompare(b.id)
    : a.created_at.localeCompare(b.created_at)
}

function ChatEntry({ message }: { message: AgentChatMessage }) {
  const working =
    message.run !== null && workingStates.includes(message.run.state)
  return (
    <li className="flex gap-2.5 py-2">
      <AuthorMark mark={markOf(message.actor)} />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <p className="flex flex-wrap items-baseline gap-x-2 text-13">
          <span className="font-semibold">{message.actor.label}</span>
          <span className="text-xs text-muted-foreground">
            <RelativeTime iso={message.created_at} />
          </span>
        </p>
        <div className="text-13 wrap-anywhere whitespace-pre-wrap">
          <MessageBody
            body={message.body}
            mentions={noMentions}
            markdown={message.kind === "run"}
          />
        </div>
        {working ? (
          <span className="text-xs text-muted-foreground">
            Observer is working on it
          </span>
        ) : null}
      </div>
    </li>
  )
}

function ChatMessages({ chatId }: { chatId: string }) {
  const today = useToday()
  const query = useInfiniteQuery(agentChatQuery(chatId))
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title="Could not load the chat"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  if (query.data === undefined) {
    return (
      <div aria-busy="true" className="flex flex-col gap-3">
        <Skeleton className="h-10 rounded-card" />
        <Skeleton className="h-10 rounded-card" />
      </div>
    )
  }
  const messages = uniqueById(query.data.pages, (page) => page.messages)
    .filter((message) => shownKinds.includes(message.kind))
    .sort(byCreation)
  return (
    <div className="flex flex-col gap-2">
      {query.hasNextPage ? (
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          disabled={query.isFetchingNextPage}
          focusableWhenDisabled
          onClick={() => void query.fetchNextPage()}
        >
          {query.isFetchingNextPage ? "Loading…" : "Show earlier messages"}
        </Button>
      ) : null}
      {query.isFetchNextPageError ? (
        <LoadProblem
          title="Could not load earlier messages"
          detail={loadProblemText(query.error)}
          retrying={query.isFetchingNextPage}
          onRetry={() => void query.fetchNextPage()}
        />
      ) : null}
      {messages.length === 0 ? (
        <Muted>No questions yet. Ask about what this agent has found.</Muted>
      ) : (
        <ol aria-label="Chat" className="flex flex-col">
          {withDayBreaks(
            messages.map((message) => ({
              key: message.id,
              at: message.created_at,
              message,
            })),
            today
          ).map((row) =>
            row.kind === "day" ? (
              <DayBreakRow key={row.key} label={row.label} />
            ) : (
              <ChatEntry key={row.entry.key} message={row.entry.message} />
            )
          )}
        </ol>
      )}
    </div>
  )
}

function AskBox({ chatId, agentName }: { chatId: string; agentName: string }) {
  const [text, setText] = useState("")
  const ask = useAskInAgentChat(chatId)
  const body = text.trim()
  const send = () => {
    if (body === "" || ask.isPending) return
    ask.mutate(
      {
        body,
        clientId: crypto.randomUUID(),
        timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      },
      { onSuccess: () => setText("") }
    )
  }
  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    send()
  }
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      event.key !== "Enter" ||
      event.shiftKey ||
      event.nativeEvent.isComposing
    ) {
      return
    }
    event.preventDefault()
    send()
  }
  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-1.5">
      <div className="flex items-end gap-2 rounded-card border bg-card p-2">
        <Textarea
          aria-label={`Ask about ${agentName}'s runs`}
          placeholder={`Ask about ${agentName}'s runs`}
          rows={1}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
          className="max-h-40 min-h-0 flex-1 resize-none border-0 bg-transparent px-1 shadow-none focus-visible:ring-0"
        />
        <Button
          type="submit"
          size="icon-sm"
          variant="default"
          aria-label="Send"
          disabled={body === "" || ask.isPending}
          focusableWhenDisabled
        >
          <ArrowUpIcon aria-hidden="true" />
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">
        Observer answers, and everyone who can read this agent sees the chat.
      </p>
      {ask.isError ? (
        <p role="alert" className="text-13 text-destructive">
          {problemText(ask.error, {
            notFound: "This chat is no longer available.",
          })}
        </p>
      ) : null}
    </form>
  )
}

export function AgentChat({
  chatId,
  agentName,
}: {
  chatId: string | null
  agentName: string
}) {
  if (chatId === null) return null
  return (
    <section aria-label="Chat" className="mt-6 flex flex-col gap-2">
      <h3 className="text-13 font-semibold">Chat</h3>
      <ChatMessages chatId={chatId} />
      <ComposerDock>
        <AskBox chatId={chatId} agentName={agentName} />
      </ComposerDock>
    </section>
  )
}
