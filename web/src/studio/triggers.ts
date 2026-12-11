import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap, type ProblemTexts } from "@/api/errors"
import { agentKeys, savedAgentKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { noCursor } from "@/lib/paging"

export type SavedAgentTrigger = components["schemas"]["SavedAgentTrigger"]
export type SavedAgentWake = components["schemas"]["SavedAgentWake"]
export type TriggerBacktest = components["schemas"]["SavedAgentTriggerBacktest"]
export type CreateTrigger =
  components["schemas"]["CreateSavedAgentTriggerRequest"]
export type UpdateTrigger =
  components["schemas"]["UpdateSavedAgentTriggerRequest"]

const wakePageSize = 20

export function savedAgentTriggersQuery(id: string) {
  return queryOptions({
    queryKey: savedAgentKeys.triggers(id),
    queryFn: ({ signal }) =>
      api
        .GET("/saved-agents/{id}/triggers", {
          params: { path: { id } },
          signal,
        })
        .then(unwrap)
        .then((body) => body.triggers),
    staleTime: 5_000,
  })
}

export function savedAgentWakesQuery(id: string) {
  return infiniteQueryOptions({
    queryKey: savedAgentKeys.wakes(id),
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/saved-agents/{id}/wakes", {
          params: {
            path: { id },
            query: {
              limit: wakePageSize,
              ...(pageParam === undefined ? {} : { cursor: pageParam }),
            },
          },
          signal,
        })
        .then(unwrap),
    initialPageParam: noCursor,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    staleTime: 5_000,
  })
}

function useRefresh() {
  const queryClient = useQueryClient()
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: savedAgentKeys.all }),
      queryClient.invalidateQueries({ queryKey: agentKeys.all }),
    ])
}

export function useCreateTrigger(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (body: CreateTrigger) =>
      api
        .POST("/saved-agents/{id}/triggers", {
          params: { path: { id } },
          body,
        })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useUpdateTrigger(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: ({
      triggerId,
      body,
    }: {
      triggerId: string
      body: UpdateTrigger
    }) =>
      api
        .PATCH("/saved-agents/{id}/triggers/{trigger_id}", {
          params: { path: { id, trigger_id: triggerId } },
          body,
        })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useDeleteTrigger(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (triggerId: string) =>
      api
        .DELETE("/saved-agents/{id}/triggers/{trigger_id}", {
          params: { path: { id, trigger_id: triggerId } },
        })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useBacktestTrigger(id: string) {
  return useMutation({
    mutationFn: (body: CreateTrigger) =>
      api
        .POST("/saved-agents/{id}/triggers/backtest", {
          params: { path: { id } },
          body,
        })
        .then(unwrap),
  })
}

export const triggerProblems: ProblemTexts = {
  codes: {
    scope_not_readable: "The owner cannot read part of this trigger's scope.",
    trigger_limit:
      "This agent has as many triggers as it may have, or the workspace has as many rules as it may have.",
  },
  notFound: "This trigger or its agent no longer exists.",
}
