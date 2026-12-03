import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useRouteContext } from "@tanstack/react-router"
import { ChevronLeftIcon, LockIcon, ShareIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { useChat } from "@/chat/chats-queries"
import { useHistoryPanel } from "@/chat/history-store"
import type { Subject } from "@/conversation/send-plan"
import { useNarrow } from "@/lib/use-narrow"
import { observeRequestQuery, useObserveRequest } from "@/observe/queries"
import { privateChatText, runWords } from "@/observe/run-words"
import { PhoneHeader } from "@/shell/phone-header"
import { TopRowActions } from "@/shell/top-row-actions"
import { TopRowTitle } from "@/shell/top-row-title"

import {
  headerShare,
  latestOwnAnswer,
  noAnswerToShare,
  type HeaderShare,
} from "./share-model"
import { HeaderSharePanel } from "./share-preview"

type Visibility = { text: string; detail: string }

const onlyYou: Visibility = {
  text: "Only you",
  detail: "Only you and Admins can read this chat.",
}

const phoneIconButton =
  "grid size-11 flex-none place-items-center rounded-control text-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"

function BenchHeader({
  title,
  visibility,
  share,
  shareOnDesktop,
  onShare,
}: {
  title: string
  visibility: Visibility
  share: HeaderShare
  shareOnDesktop: boolean
  onShare: () => void
}) {
  const narrow = useNarrow()
  const reasonId = useId()
  const phoneReasonId = useId()
  const reason = "reason" in share ? share.reason : null
  return (
    <>
      <TopRowTitle>
        <span aria-current="page" className="min-w-0 truncate font-medium">
          {title}
        </span>
      </TopRowTitle>
      {narrow ? null : (
        <TopRowActions>
          <div className="order-last flex items-center gap-1.5">
            <span
              title={visibility.detail}
              className="inline-flex h-[22px] items-center gap-1 rounded-chip bg-muted px-1.5 text-xs text-muted-foreground"
            >
              <LockIcon aria-hidden="true" className="size-3" />
              {visibility.text}
              <span className="sr-only">. {visibility.detail}</span>
            </span>
            {!shareOnDesktop ? null : (
              <>
                <Button
                  variant="outline"
                  disabled={reason !== null}
                  focusableWhenDisabled
                  aria-describedby={reason === null ? undefined : reasonId}
                  title={reason ?? undefined}
                  onClick={onShare}
                >
                  <ShareIcon aria-hidden="true" />
                  Share
                </Button>
                {reason === null ? null : (
                  <span id={reasonId} hidden>
                    {reason}
                  </span>
                )}
              </>
            )}
          </div>
        </TopRowActions>
      )}
      <PhoneHeader>
        <header className="sticky top-0 z-10 hidden h-14 flex-none items-center gap-0.5 border-b bg-background px-1 narrow:flex">
          <Link
            to="/chats"
            aria-label="Back to chats"
            className={phoneIconButton}
          >
            <ChevronLeftIcon aria-hidden="true" className="size-5" />
          </Link>
          <div className="flex min-w-0 flex-1 flex-col px-1">
            <span className="truncate text-base leading-5 font-semibold">
              {title}
            </span>
            <span className="text-xs text-muted-foreground">
              {visibility.text}
            </span>
          </div>
          <button
            type="button"
            aria-label="Share"
            aria-describedby={reason === null ? undefined : phoneReasonId}
            disabled={reason !== null}
            className={phoneIconButton}
            onClick={onShare}
          >
            <ShareIcon aria-hidden="true" className="size-5" />
          </button>
          {reason === null ? null : (
            <span id={phoneReasonId} hidden>
              {reason}
            </span>
          )}
        </header>
      </PhoneHeader>
    </>
  )
}

export function AskBenchHeader() {
  return (
    <BenchHeader
      title="New chat"
      visibility={onlyYou}
      share={{ reason: noAnswerToShare }}
      shareOnDesktop={false}
      onShare={() => undefined}
    />
  )
}

function subjectOf(about: {
  dashboard_id: string | null
  observation_id: string | null
}): Subject | null {
  if (about.dashboard_id !== null) {
    return { kind: "dashboard", id: about.dashboard_id }
  }
  if (about.observation_id !== null) {
    return { kind: "observation", id: about.observation_id }
  }
  return null
}

export function ChatBenchHeader({ requestId }: { requestId: string }) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const setHistoryOpen = useHistoryPanel((state) => state.setOpen)
  const root = useObserveRequest(requestId)
  const chat = useChat(root.data?.chat_id ?? undefined)
  const turns = chat.data?.turns ?? (root.data === undefined ? [] : [root.data])
  const answerId = latestOwnAnswer(turns, principal.id)
  const answer = useQuery({
    ...observeRequestQuery(answerId ?? ""),
    enabled: answerId !== null,
  })
  const [open, setOpen] = useState(false)

  const about = subjectOf(
    chat.data?.chat ?? {
      dashboard_id: root.data?.dashboard_id ?? null,
      observation_id: null,
    }
  )
  const share: HeaderShare =
    answerId === null || answer.data === undefined
      ? { reason: noAnswerToShare }
      : headerShare(answer.data, about)
  const owner = root.data?.requested_by
  const visibility: Visibility =
    owner === undefined || owner.id === principal.id
      ? onlyYou
      : {
          text: `Only ${owner.name}`,
          detail: `Only ${owner.name} and Admins can read this chat.`,
        }
  const title =
    chat.data?.chat.title ??
    (root.data === undefined
      ? "Chat"
      : (runWords(root.data) ?? privateChatText))

  return (
    <>
      <BenchHeader
        title={title}
        visibility={visibility}
        share={share}
        shareOnDesktop
        onShare={() => {
          setHistoryOpen(false)
          setOpen(true)
        }}
      />
      {open && answerId !== null && "pick" in share ? (
        <HeaderSharePanel
          key={answerId}
          requestId={answerId}
          pick={share.pick}
          target={share.target}
          onClose={() => setOpen(false)}
        />
      ) : null}
    </>
  )
}
