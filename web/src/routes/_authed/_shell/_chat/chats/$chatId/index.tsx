import { createFileRoute } from "@tanstack/react-router"

import { ChatBenchHeader } from "@/bench/bench-header"
import { ChatPage } from "@/chat/chat-page"

type ChatSearch = { message?: string }

export const Route = createFileRoute("/_authed/_shell/_chat/chats/$chatId/")({
  validateSearch: (search: Record<string, unknown>): ChatSearch =>
    typeof search.message === "string" && search.message !== ""
      ? { message: search.message }
      : {},
  staticData: {
    crumbs: [{ label: "Chats", to: "/chats" }],
    pageTitle: true,
    phoneHeader: true,
  },
  component: ChatRoute,
})

function ChatRoute() {
  const { chatId } = Route.useParams()
  const { message } = Route.useSearch()
  return (
    <>
      <ChatBenchHeader key={`header-${chatId}`} chatId={chatId} />
      <ChatPage key={chatId} chatId={chatId} highlight={message} />
    </>
  )
}
