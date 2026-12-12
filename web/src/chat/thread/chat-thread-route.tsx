import { ChatBenchHeader } from "@/bench/bench-header"
import { useNarrow } from "@/lib/use-narrow"

import { ChatPage } from "../chat-page"
import { useChat } from "../chats-queries"
import { ThreadPane } from "./thread-pane"
import { ThreadView } from "./thread-view"

export type ThreadViewSearch = { view?: "page" }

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
  const place = { kind: "chat", chatId, threadId } as const
  if (narrow || view === "page") {
    return (
      <ThreadView
        key={threadId}
        chatId={chatId}
        threadId={threadId}
        placement={narrow ? "phone" : "centre"}
        place={place}
        parentLabel={title}
      />
    )
  }
  return (
    <>
      <ChatBenchHeader key={`header-${chatId}`} chatId={chatId} />
      <ChatPage
        key={chatId}
        chatId={chatId}
        highlight={threadId}
        evidence={false}
      />
      <ThreadPane
        key={threadId}
        chatId={chatId}
        threadId={threadId}
        chatTitle={title}
      />
    </>
  )
}
