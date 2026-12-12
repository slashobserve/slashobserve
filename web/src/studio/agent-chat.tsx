import { useId, useRef, useState, type KeyboardEvent } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { withDayBreaks } from "@/activity/day-label"
import { useToday } from "@/activity/timeline-list"
import { loadProblemText, problemText } from "@/api/errors"
import { ChatMessageRow } from "@/chat/chat-message-row"
import { useChatMessages } from "@/chat/chat-messages"
import { DayRow } from "@/chat/chat-page"
import { useChatScroll } from "@/chat/chat-scroll"
import { NoAgentNote } from "@/chat/no-agent-note"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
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
import { ResponderPicker } from "@/conversation/responder-menu"
import type { ResponderState } from "@/conversation/use-responder"
import { agentFailedText } from "@/conversation/use-composer"
import { useCoarsePointer } from "@/lib/coarse-pointer"
import { keysOf } from "@/lib/parse"
import { roleAtLeast } from "@/lib/roles"
import { sendsOnEnter } from "@/lib/shortcuts"
import { cn } from "@/lib/utils"
import { agentInfoQuery, useAgentInfo } from "@/observe/queries"

import { useAskInAgentChat, type SavedAgent } from "./queries"
import { kindText } from "./trigger-text"
import { useRunThreads } from "./use-run-threads"

function triggerLabel(kind: string | null | undefined): string | null {
  const known = keysOf(kindText).find((each) => each === kind)
  return known === undefined ? null : `${kindText[known]} trigger`
}

const toObserver: Delivery = { to: "agent", visibleTo: "everyone" }

function lockedResponder(agent: SavedAgent): ResponderState {
  return {
    active: true,
    groups: [],
    current: { kind: "saved", id: agent.id, name: agent.name, ownerId: null },
    choose: () => undefined,
    pick: null,
    resolving: false,
    locked: true,
    reset: () => undefined,
  }
}

function MessagesSkeleton() {
  return (
    <div aria-busy="true" className="flex flex-col gap-4 pt-4">
      <Skeleton className="h-11 w-2/3" />
      <Skeleton className="h-32 w-full rounded-card" />
    </div>
  )
}

function AgentMessages({
  agent,
  chatId,
}: {
  agent: SavedAgent
  chatId: string
}) {
  const { query, messages } = useChatMessages(chatId)
  const { threads } = useRunThreads(agent.id)
  const list = useRef<HTMLDivElement>(null)
  const today = useToday()
  const [target, setTarget] = useState<string | null>(null)
  if (query.data !== undefined && target === null) setTarget("")
  useChatScroll(list, target)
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
  const triggers = new Map(
    threads.flatMap((thread) =>
      thread.thread_id === null || thread.trigger_kind === null
        ? []
        : [[thread.thread_id, thread.trigger_kind] as const]
    )
  )
  const rows = withDayBreaks(
    messages.map((message) => ({
      key: message.id,
      at: message.created_at,
      message,
    })),
    today
  )
  return (
    <div
      ref={list}
      role="region"
      aria-label="Conversation"
      tabIndex={-1}
      className="flex w-full flex-1 flex-col pt-2 pb-6 outline-none"
    >
      {query.hasNextPage ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="self-center"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          Earlier messages
        </Button>
      ) : null}
      {target === null ? (
        <MessagesSkeleton />
      ) : messages.length === 0 ? (
        <p className="py-6 text-center text-13 text-muted-foreground">
          It has not run yet.
        </p>
      ) : (
        rows.map((row) => {
          if (row.kind === "day") {
            return <DayRow key={row.key} label={row.label} />
          }
          const message = row.entry.message
          const kind = triggers.get(message.id)
          return (
            <ChatMessageRow
              key={row.entry.key}
              chatId={chatId}
              message={message}
              highlighted={false}
              agent={{
                savedAgentId: agent.id,
                trigger: triggerLabel(kind),
              }}
            />
          )
        })
      )}
    </div>
  )
}

function AskBox({ agent, chatId }: { agent: SavedAgent; chatId: string }) {
  const errorId = useId()
  const field = useRef<HTMLTextAreaElement | null>(null)
  const clientId = useRef(crypto.randomUUID())
  const coarse = useCoarsePointer()
  const queryClient = useQueryClient()
  const info = useAgentInfo()
  const [text, setText] = useState("")
  const [unreachable, setUnreachable] = useState(false)
  const ask = useAskInAgentChat(chatId)
  const gate = deliveryGate(
    {
      ...ungated,
      agentAvailable: info.data?.available,
      agentLoad: agentLoadOf(info),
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
  const label = `Ask ${agent.name}, or write to everyone here`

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
        aria-label={label}
        onSubmit={(event) => {
          event.preventDefault()
          send()
        }}
        className={composerFrameClass}
      >
        <textarea
          ref={field}
          aria-label={label}
          aria-describedby={problem === null ? undefined : errorId}
          aria-invalid={problem !== null || undefined}
          value={text}
          rows={1}
          placeholder={label}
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
          <RecipientLine
            recipient={agent.name}
            picker={
              <ResponderPicker state={lockedResponder(agent)} variant="line" />
            }
            onlyYou={false}
            runHint={null}
          />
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

export function AgentChat({ agent }: { agent: SavedAgent }) {
  if (agent.chat_id === null) return null
  return (
    <div className="mx-auto flex min-h-full w-full max-w-[820px] flex-col">
      <AgentMessages agent={agent} chatId={agent.chat_id} />
      <AgentAskDock agent={agent} />
    </div>
  )
}

export function AgentAskDock({ agent }: { agent: SavedAgent }) {
  const { principal } = useRouteContext({ from: "/_authed" })
  if (agent.chat_id === null) return null
  if (agent.protocol === "a2a" || !roleAtLeast(principal.role, "editor")) {
    return null
  }
  return (
    <ComposerDock>
      <AskBox agent={agent} chatId={agent.chat_id} />
    </ComposerDock>
  )
}
