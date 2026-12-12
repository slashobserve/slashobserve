import { useId, useRef, useState, type KeyboardEvent } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"
import { useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { withDayBreaks } from "@/activity/day-label"
import { DayBreakRow, useToday } from "@/activity/timeline-list"
import { loadProblemText, problemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { NoAgentNote } from "@/chat/no-agent-note"
import { holdingText } from "@/conversation/composer"
import {
  ComposerSendButton,
  RecipientLine,
  composerFrameClass,
  composerFullTextClass,
  composerTextareaClass,
} from "@/conversation/composer-parts"
import {
  agentLoadOf,
  deliveryGate,
  ungated,
  type Delivery,
} from "@/conversation/delivery"
import { agentFailedText } from "@/conversation/use-composer"
import { useCoarsePointer } from "@/lib/coarse-pointer"
import { roleAtLeast } from "@/lib/roles"
import { sendsOnEnter } from "@/lib/shortcuts"
import { agentInfoQuery, useAgentInfo } from "@/observe/queries"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { MessageBody } from "@/comments/message-body"
import { writtenByPerson } from "@/comments/message-text"
import { cn } from "@/lib/utils"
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
const toObserver: Delivery = { to: "agent", visibleTo: "everyone" }

function byCreation(a: AgentChatMessage, b: AgentChatMessage): number {
  return (
    Date.parse(a.created_at) - Date.parse(b.created_at) ||
    a.id.localeCompare(b.id)
  )
}

function ChatEntry({ message }: { message: AgentChatMessage }) {
  const person = writtenByPerson(message.actor)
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
        <div
          className={cn(
            "text-13 wrap-anywhere",
            !person && "whitespace-pre-wrap"
          )}
        >
          <MessageBody
            body={message.body}
            mentions={noMentions}
            markdown={person}
            codeSpans={!person}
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
        <Muted>No questions yet.</Muted>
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
  const errorId = useId()
  const field = useRef<HTMLTextAreaElement | null>(null)
  const clientId = useRef(crypto.randomUUID())
  const coarse = useCoarsePointer()
  const queryClient = useQueryClient()
  const agent = useAgentInfo()
  const [text, setText] = useState("")
  const [unreachable, setUnreachable] = useState(false)
  const ask = useAskInAgentChat(chatId)
  const gate = deliveryGate(
    {
      ...ungated,
      agentAvailable: agent.data?.available,
      agentLoad: agentLoadOf(agent),
    },
    toObserver
  )
  const body = text.trim()
  const held = gate.kind === "hold"
  const refusal = ask.data?.run_refusal?.message ?? null
  const problem = unreachable
    ? agentFailedText
    : ask.isError
      ? problemText(ask.error, {
          notFound: "This chat is no longer available.",
        })
      : refusal

  if (gate.kind === "no-model") return <NoAgentNote />

  function send() {
    if (body === "" || ask.isPending || held) return
    if (gate.kind === "unreachable") {
      setUnreachable(true)
      void queryClient.invalidateQueries({
        queryKey: agentInfoQuery().queryKey,
      })
      return
    }
    setUnreachable(false)
    ask.mutate(
      {
        body,
        clientId: clientId.current,
        timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      },
      {
        onSuccess: () => {
          clientId.current = crypto.randomUUID()
          setText((now) => (now.trim() === body ? "" : now))
          field.current?.focus()
        },
      }
    )
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (!sendsOnEnter(event, coarse)) return
    event.preventDefault()
    send()
  }

  return (
    <div className="flex w-full flex-col gap-1.5">
      <form
        aria-label={`Ask about ${agentName}'s runs`}
        onSubmit={(event) => {
          event.preventDefault()
          send()
        }}
        className={composerFrameClass}
      >
        <textarea
          ref={field}
          aria-label={`Ask about ${agentName}'s runs`}
          aria-describedby={problem === null ? undefined : errorId}
          aria-invalid={problem !== null || undefined}
          value={text}
          rows={1}
          placeholder={`Ask about ${agentName}'s runs`}
          enterKeyHint={coarse ? "enter" : "send"}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
          className={cn(
            composerTextareaClass,
            composerFullTextClass,
            "max-h-60"
          )}
        />
        <div className="flex items-center justify-between gap-2 pt-1 pr-2 pb-2 pl-3">
          <RecipientLine recipient="Observer" onlyYou={false} runHint={null} />
          <ComposerSendButton
            label="Send"
            empty={body === ""}
            disabled={ask.isPending || held}
            busy={ask.isPending}
          />
        </div>
      </form>
      <div className="flex flex-col gap-1 text-13">
        {held ? (
          <p role="status" className="text-xs text-muted-foreground">
            {holdingText}
          </p>
        ) : null}
        {problem === null ? null : (
          <p id={errorId} role="alert" className="text-xs text-status-critical">
            {problem}
          </p>
        )}
      </div>
    </div>
  )
}

export function AgentChat({ chatId }: { chatId: string | null }) {
  if (chatId === null) return null
  return (
    <section aria-label="Chat" className="mt-6 flex flex-col gap-2">
      <h3 className="text-13 font-semibold">Chat</h3>
      <ChatMessages chatId={chatId} />
    </section>
  )
}

export function AgentAskDock({
  chatId,
  agentName,
  answersQuestions,
}: {
  chatId: string | null
  agentName: string
  answersQuestions: boolean
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  if (chatId === null) return null
  if (!answersQuestions || !roleAtLeast(principal.role, "editor")) return null
  return (
    <ComposerDock>
      <AskBox chatId={chatId} agentName={agentName} />
    </ComposerDock>
  )
}
