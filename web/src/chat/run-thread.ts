import type { QueryClient } from "@tanstack/react-query"

import { observeRequestQuery } from "@/observe/queries"

import {
  chatMessagesPage,
  type ChatMessage,
  type ChatMessagesPage,
} from "./chat-messages"

const scanPages = 20

export type RunPlace =
  | { kind: "thread"; chatId: string; threadId: string }
  | { kind: "message"; chatId: string; messageId: string }
  | { kind: "chat"; chatId: string }

export function placeOfRun(
  chatId: string,
  runId: string,
  messages: readonly ChatMessage[]
): RunPlace | null {
  for (const message of messages) {
    if (message.thread?.digest?.run?.id === runId) {
      return { kind: "thread", chatId, threadId: message.id }
    }
    if (message.run?.id === runId) {
      return message.thread === null
        ? { kind: "message", chatId, messageId: message.id }
        : { kind: "thread", chatId, threadId: message.id }
    }
  }
  return null
}

export async function resolveRunPlace(
  queryClient: QueryClient,
  requestId: string
): Promise<RunPlace> {
  const request = await queryClient.query(observeRequestQuery(requestId))
  const chatId = request.chat_id ?? request.id
  let cursor: string | undefined
  for (let index = 0; index < scanPages; index += 1) {
    let page: ChatMessagesPage
    try {
      page = await chatMessagesPage(chatId, cursor)
    } catch {
      break
    }
    const place = placeOfRun(chatId, requestId, page.messages)
    if (place !== null) return place
    if (page.next_cursor === null) break
    cursor = page.next_cursor
  }
  return { kind: "chat", chatId }
}
