import { Link, useRouteContext } from "@tanstack/react-router"
import { ChevronLeftIcon, LockIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { buttonVariants } from "@/components/ui/button"
import { useChat } from "@/chat/chats-queries"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"
import { useObserveRequest } from "@/observe/queries"
import { privateChatText, runWords } from "@/observe/run-words"
import { PhoneHeader } from "@/shell/phone-header"
import { TopRowActions } from "@/shell/top-row-actions"
import { TopRowTitle, topRowTitleClass } from "@/shell/top-row-title"

type Visibility = { text: string; detail: string }

const onlyYou: Visibility = {
  text: "Only you",
  detail: "Only you and Admins can read this chat.",
}

function BenchHeader({
  title,
  visibility,
}: {
  title: string
  visibility: Visibility
}) {
  const narrow = useNarrow()
  return (
    <>
      <TopRowTitle>
        <span aria-current="page" className={topRowTitleClass}>
          {title}
        </span>
      </TopRowTitle>
      {narrow ? null : (
        <TopRowActions>
          <div className="order-last flex items-center gap-1.5">
            <Badge title={visibility.detail}>
              <LockIcon aria-hidden="true" />
              {visibility.text}
              <span className="sr-only">. {visibility.detail}</span>
            </Badge>
          </div>
        </TopRowActions>
      )}
      <PhoneHeader>
        <header className="sticky top-0 z-10 hidden h-14 flex-none items-center gap-0.5 border-b bg-background px-1 narrow:flex">
          <Link
            to="/chats"
            aria-label="Back to chats"
            className={cn(buttonVariants({ size: "icon-touch" }))}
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
        </header>
      </PhoneHeader>
    </>
  )
}

export function AskBenchHeader() {
  return <BenchHeader title="New chat" visibility={onlyYou} />
}

export function ChatBenchHeader({ requestId }: { requestId: string }) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const root = useObserveRequest(requestId)
  const chat = useChat(root.data?.chat_id ?? undefined)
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

  return <BenchHeader title={title} visibility={visibility} />
}
