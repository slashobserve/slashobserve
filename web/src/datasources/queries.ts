import { createContext, useContext, useMemo } from "react"
import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { datasourceKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { followCursor } from "@/lib/follow-cursor"

export type DatasourceStatus = components["schemas"]["DatasourceStatus"]

export type DatasourceRef = Pick<DatasourceStatus, "uid" | "type">

const ProvidedDatasources = createContext<readonly DatasourceRef[] | undefined>(
  undefined
)

export const DatasourceListProvider = ProvidedDatasources.Provider

type DatasourceList = components["schemas"]["DatasourceList"]

const everyPageSize = 250
const everyPageLimit = 100

export function datasourcesQuery() {
  return queryOptions({
    queryKey: datasourceKeys.list(),
    queryFn: async ({ signal }) => ({
      datasources: await followCursor(
        (cursor) =>
          api
            .GET("/datasources", {
              params: {
                query: {
                  limit: everyPageSize,
                  ...(cursor === undefined ? {} : { cursor }),
                },
              },
              signal,
            })
            .then(unwrap)
            .then((page) => ({
              items: page.datasources,
              next: page.next_cursor,
            })),
        everyPageLimit
      ),
    }),
    select: (data) => data.datasources,
  })
}

export function datasourcePageQuery(page: number, pageSize: number) {
  return queryOptions({
    queryKey: datasourceKeys.page(page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/datasources", {
          params: { query: { limit: pageSize, offset: (page - 1) * pageSize } },
          signal,
        })
        .then(unwrap),
    placeholderData: (previous) => previous,
  })
}

export function useRecheckDatasource() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (uid: string) =>
      api
        .POST("/datasources/{uid}/recheck", { params: { path: { uid } } })
        .then(unwrap),
    onSuccess: (status) => {
      const replace = (datasource: DatasourceStatus) =>
        datasource.uid === status.uid ? status : datasource
      queryClient.setQueryData<{ datasources: DatasourceStatus[] }>(
        datasourceKeys.list(),
        (list) =>
          list === undefined
            ? list
            : { datasources: list.datasources.map(replace) }
      )
      queryClient.setQueriesData<DatasourceList>(
        { queryKey: [...datasourceKeys.all, "page"] },
        (list) =>
          list === undefined
            ? list
            : { ...list, datasources: list.datasources.map(replace) }
      )
    },
  })
}

const unhealthyPollMs = 15_000

function pollWhileUnhealthy(
  list: { datasources: readonly DatasourceStatus[] } | undefined
): number | false {
  return list?.datasources.some((datasource) => !datasource.healthy)
    ? unhealthyPollMs
    : false
}

export function useDatasources() {
  const provided = useContext(ProvidedDatasources)
  const query = useQuery({
    ...datasourcesQuery(),
    staleTime: 60_000,
    refetchInterval: (current) => pollWhileUnhealthy(current.state.data),
    enabled: provided === undefined,
  })
  const listed = useMemo(() => provided?.map(listedOnly), [provided])
  return listed === undefined ? query : { ...query, data: listed }
}

function listedOnly(ref: DatasourceRef): DatasourceStatus {
  return {
    uid: ref.uid,
    type: ref.type,
    name: ref.uid,
    source: "file",
    healthy: true,
    health_state: "healthy",
    checked_at: "",
    dashboard_count: 0,
  }
}

export function datasourceTypeOf(
  list: readonly DatasourceRef[] | undefined,
  uid: string
): string | undefined {
  return list?.find((datasource) => datasource.uid === uid)?.type
}
