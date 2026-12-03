import {
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import {
  chatKeys,
  observeKeys,
  signalKeys,
  type SignalParams,
} from "@/api/keys"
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

export function signalQuery(params: SignalParams) {
  return {
    ...(params.window === undefined ? {} : { window: params.window }),
    ...(params.services === undefined || params.services.length === 0
      ? {}
      : { service: params.services }),
    ...(params.datasources === undefined || params.datasources.length === 0
      ? {}
      : { datasource: params.datasources }),
    ...(params.asOf === undefined ? {} : { as_of: params.asOf }),
  }
}

export function signalChangesQuery(params: SignalParams) {
  return queryOptions({
    queryKey: signalKeys.changed(params),
    queryFn: ({ signal }) =>
      api
        .GET("/signals/changed", {
          params: { query: { ...signalQuery(params), limit: 5 } },
          signal,
        })
        .then(unwrap),
    staleTime: signalStaleMs,
    refetchInterval: (query) =>
      params.asOf === undefined
        ? (query.state.data?.refresh_seconds ?? 300) * 1000
        : false,
  })
}

export function suggestionsQuery(params: SignalParams) {
  return queryOptions({
    queryKey: signalKeys.suggestions(params),
    queryFn: ({ signal }) =>
      api
        .GET("/signals/suggestions", {
          params: {
            query: {
              ...signalQuery(params),
              limit: 4,
              ...(params.tz === undefined ? {} : { tz: params.tz }),
            },
          },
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
