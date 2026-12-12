import { createFileRoute } from "@tanstack/react-router"

import { ChatLayout } from "@/chat/thread/chat-thread-route"

type ChatSearch = { message?: string }

export const Route = createFileRoute("/_authed/_shell/_chat/chats/$chatId")({
  validateSearch: (search: Record<string, unknown>): ChatSearch =>
    typeof search.message === "string" && search.message !== ""
      ? { message: search.message }
      : {},
  component: ChatLayoutRoute,
})

function ChatLayoutRoute() {
  const { chatId } = Route.useParams()
  const { message } = Route.useSearch()
  return <ChatLayout chatId={chatId} message={message} />
}
