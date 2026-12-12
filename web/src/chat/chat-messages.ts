import { useEffect } from "react"
import { infiniteQueryOptions, useInfiniteQuery } from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { noCursor } from "@/lib/paging"
import { uniqueById } from "@/lib/unique-by-id"

export type ChatMessage = components["schemas"]["ChatMessage"]
export type ChatMessagesPage = components["schemas"]["ChatMessages"]

const pageSize = 50
const livePollMs = 5000

const workingStates: ReadonlySet<string> = new Set([
  "queued",
  "running",
  "canceling",
  "input_required",
])

export function isWorking(state: string | undefined): boolean {
  return state !== undefined && workingStates.has(state)
}

function messageIsLive(message: ChatMessage): boolean {
  return (
    isWorking(message.run?.state) ||
    isWorking(message.thread?.digest?.run?.state)
  )
}

export function chatMessagesPage(
  chatId: string,
  cursor: string | undefined,
  signal?: AbortSignal
) {
  return api
    .GET("/chats/{id}/messages", {
      params: {
        path: { id: chatId },
        query: {
          limit: pageSize,
          ...(cursor === undefined ? {} : { cursor }),
        },
      },
      ...(signal === undefined ? {} : { signal }),
    })
    .then(unwrap)
}

export function chatMessagesQuery(chatId: string) {
  return infiniteQueryOptions({
    queryKey: chatKeys.messages(chatId),
    queryFn: ({ pageParam, signal }) =>
      chatMessagesPage(chatId, pageParam, signal),
    initialPageParam: noCursor,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    staleTime: 2_000,
    refetchInterval: (query) =>
      query.state.data?.pages.some((page) => page.messages.some(messageIsLive))
        ? livePollMs
        : false,
  })
}

function oldestFirst(pages: readonly ChatMessagesPage[]): ChatMessage[] {
  return uniqueById(pages, (page) => page.messages).reverse()
}

export function useChatMessages(chatId: string) {
  const query = useInfiniteQuery(chatMessagesQuery(chatId))
  const messages = oldestFirst(query.data?.pages ?? [])
  return {
    query,
    messages,
    total: query.data?.pages[0]?.total_count ?? 0,
    readOnly: query.data?.pages[0]?.read_only ?? false,
  }
}

const findPages = 20

export function useLoadUntil(
  query: ReturnType<typeof useChatMessages>["query"],
  found: boolean
) {
  const { hasNextPage, isFetchingNextPage, isFetchNextPageError } = query
  const fetched = query.data?.pages.length ?? 0
  const { fetchNextPage } = query
  useEffect(() => {
    if (found || fetched >= findPages) return
    if (hasNextPage && !isFetchingNextPage && !isFetchNextPageError) {
      void fetchNextPage({ cancelRefetch: false })
    }
  }, [
    found,
    fetched,
    hasNextPage,
    isFetchingNextPage,
    isFetchNextPageError,
    fetchNextPage,
  ])
}
