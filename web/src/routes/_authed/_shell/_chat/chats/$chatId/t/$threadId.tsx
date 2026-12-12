import { createFileRoute } from "@tanstack/react-router"

import { ChatBenchHeader } from "@/bench/bench-header"
import { ThreadPage } from "@/chat/thread-page"

export const Route = createFileRoute(
  "/_authed/_shell/_chat/chats/$chatId/t/$threadId"
)({
  staticData: {
    crumbs: [{ label: "Chats", to: "/chats" }],
    pageTitle: true,
    phoneHeader: true,
  },
  component: ThreadRoute,
})

function ThreadRoute() {
  const { chatId, threadId } = Route.useParams()
  return (
    <>
      <ChatBenchHeader key={`header-${chatId}`} chatId={chatId} />
      <ThreadPage key={threadId} chatId={chatId} threadId={threadId} />
    </>
  )
}
