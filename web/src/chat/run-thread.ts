import type { QueryClient } from "@tanstack/react-query"

import { observeRequestQuery, type ObserveRequest } from "@/observe/queries"

export type RunPlace =
  | { kind: "thread"; chatId: string; threadId: string }
  | { kind: "message"; chatId: string; messageId: string }
  | { kind: "chat"; chatId: string }

export function placeOfRun(
  request: Pick<ObserveRequest, "id" | "chat_id" | "message_id" | "thread_id">
): RunPlace {
  const chatId = request.chat_id ?? request.id
  if (request.thread_id !== null) {
    return { kind: "thread", chatId, threadId: request.thread_id }
  }
  if (request.message_id !== null) {
    return { kind: "message", chatId, messageId: request.message_id }
  }
  return { kind: "chat", chatId }
}

export async function resolveRunPlace(
  queryClient: QueryClient,
  requestId: string
): Promise<RunPlace> {
  return placeOfRun(await queryClient.query(observeRequestQuery(requestId)))
}
