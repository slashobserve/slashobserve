import { queryOptions } from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { agentKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { followCursor } from "@/lib/follow-cursor"

const everyPageSize = 250
const everyPageLimit = 100

type AgentsOverview = components["schemas"]["AgentsOverview"]
export type AgentListItem = components["schemas"]["AgentListItem"]
export type ObserveAgent = NonNullable<AgentsOverview["observe_agent"]>
export type ConnectedRow =
  components["schemas"]["AgentConnectedList"]["connected"][number]
export type ServiceAccountRow =
  components["schemas"]["AgentServiceAccountList"]["service_accounts"][number]

export function agentsQuery() {
  return queryOptions({
    queryKey: agentKeys.list(),
    queryFn: ({ signal }) => api.GET("/agents", { signal }).then(unwrap),
    staleTime: 30_000,
  })
}

export function a2aAgentsPageQuery(page: number, pageSize: number) {
  return queryOptions({
    queryKey: agentKeys.a2aPage(page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/agents", {
          params: {
            query: {
              kind: "a2a",
              limit: pageSize,
              offset: (page - 1) * pageSize,
            },
          },
          signal,
        })
        .then(unwrap),
    placeholderData: (previous) => previous,
    staleTime: 30_000,
  })
}

export function connectedPageQuery(page: number, pageSize: number) {
  return queryOptions({
    queryKey: agentKeys.connectedPage(page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/agents/connected", {
          params: { query: { limit: pageSize, offset: (page - 1) * pageSize } },
          signal,
        })
        .then(unwrap),
    placeholderData: (previous) => previous,
    staleTime: 30_000,
  })
}

export function connectedQuery() {
  return queryOptions({
    queryKey: agentKeys.connectedEvery(),
    queryFn: ({ signal }) =>
      followCursor(async (cursor) => {
        const body = await api
          .GET("/agents/connected", {
            params: {
              query: {
                limit: everyPageSize,
                ...(cursor === undefined ? {} : { cursor }),
              },
            },
            signal,
          })
          .then(unwrap)
        return { items: body.connected, next: body.next_cursor }
      }, everyPageLimit),
    staleTime: 30_000,
  })
}

export function serviceAccountsPageQuery(page: number, pageSize: number) {
  return queryOptions({
    queryKey: agentKeys.serviceAccountsPage(page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/agents/service-accounts", {
          params: { query: { limit: pageSize, offset: (page - 1) * pageSize } },
          signal,
        })
        .then(unwrap),
    placeholderData: (previous) => previous,
    staleTime: 30_000,
  })
}

export function runTakingAccountsQuery() {
  return queryOptions({
    queryKey: agentKeys.serviceAccountsEvery(),
    queryFn: ({ signal }) =>
      followCursor(async (cursor) => {
        const body = await api
          .GET("/agents/service-accounts", {
            params: {
              query: {
                limit: everyPageSize,
                ...(cursor === undefined ? {} : { cursor }),
              },
            },
            signal,
          })
          .then(unwrap)
        return { items: body.service_accounts, next: body.next_cursor }
      }, everyPageLimit),
    staleTime: 30_000,
  })
}
