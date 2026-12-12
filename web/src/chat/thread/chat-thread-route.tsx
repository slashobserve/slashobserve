import { Outlet, useMatch } from "@tanstack/react-router"

import { ChatBenchHeader } from "@/bench/bench-header"
import { useNarrow } from "@/lib/use-narrow"

import { ChatPage } from "../chat-page"
import { useChat } from "../chats-queries"
import { ThreadPane } from "./thread-pane"
import { ThreadView } from "./thread-view"

export type ThreadViewSearch = { view?: "page" }

const threadRouteId = "/_authed/_shell/_chat/chats/$chatId/t/$threadId"

export function ChatLayout({
  chatId,
  message,
}: {
  chatId: string
  message: string | undefined
}) {
  const narrow = useNarrow()
  const thread = useMatch({ from: threadRouteId, shouldThrow: false })
  const ownsPage =
    thread !== undefined && (narrow || thread.search.view === "page")
  return (
    <>
      {ownsPage ? null : (
        <>
          <ChatBenchHeader key={`header-${chatId}`} chatId={chatId} />
          <ChatPage
            key={chatId}
            chatId={chatId}
            highlight={thread?.params.threadId ?? message}
            evidence={thread === undefined}
          />
        </>
      )}
      <Outlet />
    </>
  )
}

export function ChatThreadRoute({
  chatId,
  threadId,
  view,
}: {
  chatId: string
  threadId: string
  view: ThreadViewSearch["view"]
}) {
  const narrow = useNarrow()
  const chat = useChat(chatId).data?.chat
  const title = chat?.title ?? "Chat"
  if (narrow || view === "page") {
    return (
      <ThreadView
        key={threadId}
        chatId={chatId}
        threadId={threadId}
        placement={narrow ? "phone" : "centre"}
        place={{ kind: "chat", chatId, threadId }}
        parentLabel={title}
      />
    )
  }
  return (
    <ThreadPane
      key={threadId}
      chatId={chatId}
      threadId={threadId}
      chatTitle={title}
    />
  )
}
