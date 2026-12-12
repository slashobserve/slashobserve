import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { chatKeys, observeKeys, type ChatsFilters } from "@/api/keys"
import type { components } from "@/api/schema.gen"

export type Chat = components["schemas"]["Chat"]

const activePollMs = 5000

function isLive(state: Chat["last_turn"]): boolean {
  return (
    state !== null &&
    (state.state === "queued" ||
      state.state === "running" ||
      state.state === "canceling" ||
      state.state === "input_required")
  )
}

const noChats: Chat[] = []

function chatsQuery(filters: ChatsFilters, page: number, pageSize: number) {
  return queryOptions({
    queryKey: chatKeys.list(filters, page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/chats", {
          params: {
            query: {
              ...(filters.q === undefined ? {} : { q: filters.q }),
              ...(filters.dashboardId === undefined
                ? {}
                : { dashboard_id: filters.dashboardId }),
              ...(filters.subject === undefined
                ? {}
                : { subject: filters.subject }),
              ...(filters.visibility === undefined
                ? {}
                : { visibility: filters.visibility }),
              ...(filters.scope === undefined ? {} : { scope: filters.scope }),
              limit: pageSize,
              offset: (page - 1) * pageSize,
            },
          },
          signal,
        })
        .then(unwrap),
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[2].dashboardId === filters.dashboardId
        ? previous
        : undefined,
    staleTime: 10_000,
    refetchInterval: (query) =>
      query.state.data?.chats.some((chat) => isLive(chat.last_turn))
        ? activePollMs
        : false,
  })
}

export function useChats(filters: ChatsFilters, pageSize = 20, page = 1) {
  const query = useQuery(chatsQuery(filters, page, pageSize))
  return { chats: query.data?.chats ?? noChats, query }
}

function chatQuery(id: string) {
  return queryOptions({
    queryKey: chatKeys.detail(id),
    queryFn: ({ signal }) =>
      api.GET("/chats/{id}", { params: { path: { id } }, signal }).then(unwrap),
    staleTime: 2_000,
    refetchInterval: (query) =>
      query.state.data !== undefined &&
      (isLive(query.state.data.chat.last_turn) ||
        query.state.data.chat.queued_turn !== null)
        ? activePollMs
        : false,
  })
}

export async function refreshChat(
  queryClient: QueryClient,
  id: string
): Promise<void> {
  await queryClient.query({ ...chatQuery(id), staleTime: 0 })
}

export function useChat(id: string | undefined) {
  return useQuery({ ...chatQuery(id ?? ""), enabled: id !== undefined })
}

export function useArchiveChat(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () =>
      api.DELETE("/chats/{id}", { params: { path: { id } } }).then(unwrap),
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: observeKeys.mineAll() }),
        queryClient.invalidateQueries({ queryKey: observeKeys.request(id) }),
      ]),
  })
}
