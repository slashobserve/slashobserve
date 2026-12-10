import {
  queryOptions,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { answerKeys, chatKeys, dashboardKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { panelRequestLimiter } from "@/dashboards/limiter"
import { asDashboardSpec } from "@/dashboards/queries"
import { panelRetry } from "@/dashboards/use-panel-data"
import type { Panel } from "@/spec"

export type Answer = components["schemas"]["Finding"]

const activityPage = 50

export function answerQuery(id: string) {
  return queryOptions({
    queryKey: answerKeys.one(id),
    queryFn: ({ signal }) =>
      api
        .GET("/observe/{id}/answer", { params: { path: { id } }, signal })
        .then(unwrap),
    staleTime: 60_000,
  })
}

export function answerSavedActivityQuery(dashboardId: string) {
  return queryOptions({
    queryKey: answerKeys.savedOnDashboard(dashboardId),
    queryFn: ({ signal }) =>
      api
        .GET("/activity", {
          params: {
            query: {
              dashboard_id: dashboardId,
              type: ["finding.created"],
              limit: activityPage,
            },
          },
          signal,
        })
        .then(unwrap)
        .then((body) => body.activity.map(answerIdOf)),
    staleTime: 10_000,
  })
}

type SavedActivity = components["schemas"]["ActivityEvent"]

export function answerIdOf(event: SavedActivity): string {
  const run = event.data["agent_request_id"]
  return typeof run === "string" && run !== "" ? run : event.target.id
}

export function useDashboardAnswers(dashboardId: string) {
  const ids = useQuery(answerSavedActivityQuery(dashboardId)).data
  return useQueries({
    queries: (ids ?? []).map((id) => answerQuery(id)),
    combine: (results) =>
      ids === undefined
        ? undefined
        : results.flatMap((result) =>
            result.data === undefined ? [] : [result.data.finding]
          ),
  })
}

export function evidencePanels(finding: Answer): Panel[] {
  if (finding.evidence.length === 0) return []
  return asDashboardSpec({
    specVersion: "0",
    title: finding.title,
    time: { from: finding.from, to: finding.to },
    panels: finding.evidence,
  }).panels
}

export function useAnswerPanelData({
  answerId,
  panel,
  from,
  to,
  maxDataPoints,
  enabled,
}: {
  answerId: string
  panel: Panel
  from?: string
  to?: string
  maxDataPoints?: number | undefined
  enabled: boolean
}) {
  return useQuery({
    queryKey: answerKeys.panelData(answerId, panel.id, {
      ...(from === undefined ? {} : { from }),
      ...(to === undefined ? {} : { to }),
      ...(maxDataPoints === undefined ? {} : { maxDataPoints }),
    }),
    queryFn: ({ signal }) => {
      const query: { from?: string; to?: string; max_data_points?: number } = {}
      if (from !== undefined) query.from = from
      if (to !== undefined) query.to = to
      if (maxDataPoints !== undefined) query.max_data_points = maxDataPoints
      return panelRequestLimiter.run(
        () =>
          api
            .GET("/observe/{id}/answer/panels/{panel_id}/data", {
              params: {
                path: { id: answerId, panel_id: panel.id },
                query,
              },
              signal,
            })
            .then(unwrap),
        signal
      )
    },
    enabled,
    retry: panelRetry,
    staleTime: 0,
  })
}

export function useMakeDashboard(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () =>
      api
        .POST("/observe/{id}/answer/dashboard", { params: { path: { id } } })
        .then(unwrap),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: dashboardKeys.list() })
      void queryClient.invalidateQueries({ queryKey: dashboardKeys.titles() })
      void queryClient.invalidateQueries({ queryKey: chatKeys.lists() })
      void queryClient.invalidateQueries({ queryKey: chatKeys.details() })
    },
  })
}
