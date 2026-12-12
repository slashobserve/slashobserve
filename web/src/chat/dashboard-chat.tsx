import { useEffect, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { LockIcon, PlusIcon } from "lucide-react"

import { LoadProblem } from "@/components/load-problem"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { ApiError, loadProblemText } from "@/api/errors"
import { Composer } from "@/conversation/composer"
import { ungated } from "@/conversation/delivery"
import { useComposer } from "@/conversation/use-composer"
import { observeRequestQuery, type ObserveRequest } from "@/observe/queries"

import {
  aboutLabel,
  chatToAutoOpen,
  newestChat,
  readersLabel,
} from "./chat-rows"
import { useChat, useChats, type Chat } from "./chats-queries"
import { Conversation } from "./conversation"
import {
  panelChips,
  panelTarget,
  useFocusOnPanel,
  usePanelThings,
  type ChatPanel,
} from "./panel-target"

const listedChats = 50
const newChatId = "new"

export type OpenChat = (chatId: string, options?: { replace?: boolean }) => void

type Props = {
  dashboardId: string
  dashboardTitle: string
  chatId: string | undefined
  onOpenChat: OpenChat
  panel?: ChatPanel | null
}

export function DashboardChat({
  dashboardId,
  dashboardTitle,
  chatId,
  onOpenChat,
  panel = null,
}: Props) {
  const fresh = chatId === newChatId
  const [draft, setDraft] = useState("")
  const drafting = draft.trim() !== ""
  const { chats, query } = useChats(
    { dashboardId, visibility: "private" },
    listedChats
  )
  const latestId = newestChat(chats)?.id
  const openId = fresh ? undefined : (chatId ?? latestId)
  const autoOpenId = chatToAutoOpen(chatId, latestId, drafting)
  useEffect(() => {
    if (autoOpenId !== undefined) onOpenChat(autoOpenId, { replace: true })
  }, [autoOpenId, onOpenChat])
  const open = useChat(openId)
  const turnLink =
    open.error instanceof ApiError && open.error.code === "not_found"
  const turn = useQuery({
    ...observeRequestQuery(openId ?? ""),
    enabled: turnLink,
  })
  const turnChatId = turnLink ? turn.data?.chat_id : undefined
  useEffect(() => {
    if (turnChatId != null && turnChatId !== openId) {
      onOpenChat(turnChatId, { replace: true })
    }
  }, [openId, turnChatId, onOpenChat])
  const elsewhere =
    open.data !== undefined && open.data.chat.dashboard_id !== dashboardId

  function follow(request: ObserveRequest) {
    if (request.chat_id !== null && request.chat_id !== openId) {
      onOpenChat(request.chat_id, { replace: true })
    }
  }

  const readers =
    open.data === undefined ? "Only you" : readersLabel(open.data.chat)
  const unlisted = query.data === undefined && chatId === undefined
  const failed = unlisted && query.isError

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-none items-center gap-2 px-4 pt-1 pb-1">
        <span className="inline-flex flex-none items-center gap-1 text-xs text-muted-foreground">
          <LockIcon aria-hidden="true" className="size-3" />
          {readers}
        </span>
        <Button
          variant="ghost"
          size="sm"
          className="ml-auto flex-none"
          disabled={openId === undefined}
          onClick={() => onOpenChat(newChatId)}
        >
          <PlusIcon aria-hidden="true" />
          New chat
        </Button>
      </div>
      <div className="flex min-h-0 flex-1 flex-col px-4 pt-3">
        {failed ? (
          <LoadProblem
            title="Could not load your chats"
            detail={loadProblemText(query.error)}
            retrying={query.isFetching}
            onRetry={() => void query.refetch()}
          />
        ) : unlisted ? (
          <Skeleton className="h-24 rounded-card" />
        ) : openId === undefined ? (
          <NewChat
            dashboardId={dashboardId}
            dashboardTitle={dashboardTitle}
            panel={panel}
            draft={{ value: draft, onChange: setDraft }}
            onSent={(request) =>
              onOpenChat(request.chat_id ?? request.id, { replace: true })
            }
          />
        ) : (
          <>
            <Conversation
              key={openId}
              requestId={openId}
              layout="pane"
              asks={!elsewhere}
              panel={elsewhere ? null : panel}
              onSent={follow}
            />
            {open.data !== undefined && elsewhere ? (
              <ElsewhereNote chat={open.data.chat} />
            ) : null}
          </>
        )}
      </div>
    </div>
  )
}

function NewChat({
  dashboardId,
  dashboardTitle,
  panel,
  draft,
  onSent,
}: {
  dashboardId: string
  dashboardTitle: string
  panel: ChatPanel | null
  draft: { value: string; onChange: (text: string) => void }
  onSent: (request: ObserveRequest) => void
}) {
  const contextChips = [
    {
      id: "dashboard",
      label: dashboardTitle,
      covers: { kind: "dashboard" as const, id: dashboardId },
    },
    ...panelChips(panel),
  ]
  const model = useComposer({
    subject: { kind: "dashboard", id: dashboardId },
    place: { kind: "chat", chatId: null },
    target: panelTarget(panel),
    contextChips,
    draft,
    gate: ungated,
    onSent: (sent) => (sent.via === "chat" ? onSent(sent.request) : undefined),
  })
  useFocusOnPanel(panel, model.field)
  const things = usePanelThings(dashboardId)
  return (
    <div className="flex min-h-0 flex-1 flex-col justify-end gap-3 pb-1">
      <Composer
        model={model}
        size="full"
        rows={2}
        autoFocus
        contextChips={contextChips}
        things={things}
        placeholder="Ask about this dashboard"
      />
    </div>
  )
}

function ElsewhereNote({ chat }: { chat: Chat }) {
  return (
    <p className="flex flex-none items-center gap-1.5 border-t py-3 text-13 text-muted-foreground">
      Another chat
      <Link
        to="/c/$requestId"
        params={{ requestId: chat.id }}
        className="text-foreground underline underline-offset-4"
      >
        About {aboutLabel(chat)}
      </Link>
    </p>
  )
}
