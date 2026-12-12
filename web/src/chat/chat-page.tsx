import { useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { ApiError, loadProblemText } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import { useToday } from "@/activity/timeline-list"
import { withDayBreaks } from "@/activity/day-label"
import { EvidenceRail } from "@/bench/evidence-rail"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { defaultKindAfter } from "@/conversation/composer-run"
import { useDocumentTitle } from "@/lib/document-title"
import { runningOwnTurnId } from "@/observe/conversation"
import { privateChatText, runWords } from "@/observe/run-words"

import { useChat } from "./chats-queries"
import { useChatScroll } from "./chat-scroll"
import { useChatMessages } from "./chat-messages"
import { ChatMessageRow } from "./chat-message-row"
import {
  ConversationComposer,
  chatSubject,
  type ComposerState,
} from "./conversation"
import { useOpenSent } from "./open-sent"

function MessagesSkeleton() {
  return (
    <div aria-busy="true" className="flex flex-col gap-4 pt-4">
      <Skeleton className="h-11 w-2/3" />
      <Skeleton className="h-32 w-full rounded-card" />
    </div>
  )
}

export function ChatPage({
  chatId,
  highlight,
  evidence = true,
}: {
  chatId: string
  highlight?: string | undefined
  evidence?: boolean
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const queryClient = useQueryClient()
  const { query, messages, readOnly } = useChatMessages(chatId)
  const chat = useChat(chatId)
  const list = useRef<HTMLDivElement>(null)
  const today = useToday()
  const [target, setTarget] = useState<string | null>(null)
  if (query.data !== undefined && target === null) setTarget(highlight ?? "")
  const pinToEnd = useChatScroll(list, target)
  const turns = (chat.data?.turns ?? []).map((summary) => ({
    id: summary.id,
    summary,
  }))
  const latest = chat.data?.turns.at(-1)
  const active = latest?.status === "queued" || latest?.status === "running"
  const first = chat.data?.turns.at(0)
  useDocumentTitle(
    `${
      chat.data?.chat.title ??
      (first === undefined ? "Chat" : (runWords(first) ?? privateChatText))
    } - SlashObserve`
  )
  const openSent = useOpenSent(() => {
    pinToEnd()
    void queryClient.invalidateQueries({ queryKey: chatKeys.messages(chatId) })
  })

  if (query.isError && query.data === undefined) {
    const missing =
      query.error instanceof ApiError && query.error.status === 404
    return (
      <div className="mx-auto w-full max-w-[820px]">
        <LoadProblem
          title={missing ? "Chat not found" : "Could not load this chat"}
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }

  const state: ComposerState = {
    active,
    defaultKind: defaultKindAfter(latest, false),
    replaying: false,
    afterFinding: false,
    scoped: chat.data?.chat.scope != null,
    queued: chat.data?.chat.queued_turn?.state === "waiting",
  }
  const subject = chatSubject(chat.data?.chat)
  const rows = withDayBreaks(
    messages.map((message) => ({
      key: message.id,
      at: message.created_at,
      message,
    })),
    today
  )

  return (
    <EvidenceRail turns={turns} enabled={evidence}>
      <div className="flex min-h-full flex-col items-center">
        <div
          ref={list}
          role="region"
          aria-label="Conversation"
          tabIndex={-1}
          className="flex w-full max-w-[820px] flex-1 flex-col pt-2 pb-6 outline-none"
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
          ) : (
            rows.map((row) =>
              row.kind === "day" ? (
                <DayRow key={row.key} label={row.label} />
              ) : (
                <ChatMessageRow
                  key={row.entry.key}
                  chatId={chatId}
                  message={row.entry.message}
                  highlighted={row.entry.message.id === highlight}
                />
              )
            )
          )}
        </div>
        {readOnly ? null : (
          <ComposerDock>
            <ConversationComposer
              chatId={chatId}
              subject={subject}
              dashboardTitle={chat.data?.chat.dashboard_title ?? undefined}
              panel={null}
              state={state}
              runningRequestId={runningOwnTurnId(
                chat.data?.turns ?? [],
                principal.id
              )}
              onSent={openSent}
            />
          </ComposerDock>
        )}
      </div>
    </EvidenceRail>
  )
}

export function DayRow({ label }: { label: string }) {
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
