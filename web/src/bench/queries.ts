import {
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { chatKeys, observeKeys, signalKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"

type ScopeInput = components["schemas"]["ScopeInput"]

const signalStaleMs = 60_000

export function signalServicesQuery(window: string | undefined) {
  return queryOptions({
    queryKey: signalKeys.services(window),
    queryFn: ({ signal }) =>
      api
        .GET("/signals/services", {
          params: { query: window === undefined ? {} : { window } },
          signal,
        })
        .then(unwrap),
    staleTime: signalStaleMs,
  })
}

export function useSetChatScope(chatId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (scope: ScopeInput) =>
      api
        .PUT("/chats/{id}/scope", {
          params: { path: { id: chatId } },
          body: scope,
        })
        .then(unwrap),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: chatKeys.detail(chatId) }),
        queryClient.invalidateQueries({ queryKey: observeKeys.mineAll() }),
      ]),
  })
}
