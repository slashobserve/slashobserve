import { Link } from "@tanstack/react-router"
import { ChevronLeftIcon, HistoryIcon, LockIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button, buttonVariants } from "@/components/ui/button"
import { useChat } from "@/chat/chats-queries"
import { useHistoryPanel } from "@/chat/history-store"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"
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
  visibility: Visibility | null
}) {
  const narrow = useNarrow()
  const historyOpen = useHistoryPanel((state) => state.open)
  const setHistoryOpen = useHistoryPanel((state) => state.setOpen)
  return (
    <>
      <TopRowTitle>
        <span aria-current="page" className={topRowTitleClass}>
          {title}
        </span>
      </TopRowTitle>
      {narrow || visibility === null ? null : (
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
            {visibility === null ? null : (
              <span className="text-xs text-muted-foreground">
                {visibility.text}
              </span>
            )}
          </div>
          <Button
            variant="ghost"
            size="icon-touch"
            aria-label="History"
            aria-expanded={historyOpen}
            onClick={() => setHistoryOpen(!historyOpen)}
          >
            <HistoryIcon aria-hidden="true" className="size-5" />
          </Button>
        </header>
      </PhoneHeader>
    </>
  )
}

export function AskBenchHeader() {
  return <BenchHeader title="New chat" visibility={onlyYou} />
}

export function ChatBenchHeader({ chatId }: { chatId: string }) {
  const chat = useChat(chatId).data?.chat
  const visibility: Visibility | null =
    chat === undefined
      ? onlyYou
      : chat.visibility === "shared"
        ? null
        : chat.read_only
          ? {
              text: `Only ${chat.owner.name}`,
              detail: `Only ${chat.owner.name} and Admins can read this chat.`,
            }
          : onlyYou
  return <BenchHeader title={chat?.title ?? "Chat"} visibility={visibility} />
}
