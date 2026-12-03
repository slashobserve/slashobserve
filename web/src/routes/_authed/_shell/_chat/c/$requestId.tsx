import { createFileRoute } from "@tanstack/react-router"

import { ChatBenchHeader } from "@/bench/bench-header"
import { Conversation } from "@/chat/conversation"

export const Route = createFileRoute("/_authed/_shell/_chat/c/$requestId")({
  staticData: {
    crumbs: [{ label: "Chats", to: "/chats" }],
    pageTitle: true,
    phoneHeader: true,
  },
  component: ObserveRoute,
})

function ObserveRoute() {
  const { requestId } = Route.useParams()
  return (
    <>
      <ChatBenchHeader key={`header-${requestId}`} requestId={requestId} />
      <Conversation key={requestId} requestId={requestId} layout="page" />
    </>
  )
}
