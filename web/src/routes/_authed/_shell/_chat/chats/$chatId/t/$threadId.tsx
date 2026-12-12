import { createFileRoute } from "@tanstack/react-router"

import {
  ChatThreadRoute,
  type ThreadViewSearch,
} from "@/chat/thread/chat-thread-route"

export const Route = createFileRoute(
  "/_authed/_shell/_chat/chats/$chatId/t/$threadId"
)({
  validateSearch: (search: Record<string, unknown>): ThreadViewSearch =>
    search.view === "page" ? { view: "page" } : {},
  staticData: {
    crumbs: [{ label: "Chats", to: "/chats" }],
    pageTitle: true,
    phoneHeader: true,
  },
  component: ThreadRoute,
})

function ThreadRoute() {
  const { chatId, threadId } = Route.useParams()
  const { view } = Route.useSearch()
  return <ChatThreadRoute chatId={chatId} threadId={threadId} view={view} />
}
