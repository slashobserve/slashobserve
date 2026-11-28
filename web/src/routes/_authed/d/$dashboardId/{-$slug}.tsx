import { useEffect, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { createFileRoute, redirect, useRouter } from "@tanstack/react-router"

import { ApiError } from "@/api/errors"
import { DashboardLoadError } from "@/dashboards/load-error"
import { DashboardNotFound } from "@/dashboards/not-found"
import { DashboardPage } from "@/dashboards/dashboard-page"
import { DashboardPageSkeleton } from "@/dashboards/dashboard-page-skeleton"
import {
  dashboardVersionQuery,
  latestDashboardQuery,
} from "@/dashboards/queries"
import {
  searchFromState,
  searchWithoutLegacyTab,
  useDashboardSearch,
  validateDashboardSearch,
  type DashboardSearchParams,
} from "@/dashboards/search"
import { useRecordRecent } from "@/home/recent"
import { datasourcesQuery } from "@/datasources/queries"
import { useRecordView } from "@/health/record-view"
import { dashboardLink } from "@/lib/links"
import { agentInfoQuery } from "@/observe/queries"

export const Route = createFileRoute("/_authed/d/$dashboardId/{-$slug}")({
  validateSearch: (raw: Record<string, unknown>): DashboardSearchParams =>
    searchFromState(validateDashboardSearch(raw)),
  beforeLoad: ({ location, params }) => {
    const search = searchWithoutLegacyTab(location.search)
    if (search === undefined) return
    throw redirect({
      to: "/d/$dashboardId/{-$slug}",
      params,
      search,
      replace: true,
    })
  },
  loaderDeps: ({ search }) => ({
    version: validateDashboardSearch(search).version,
  }),
  loader: async ({ context, params, deps }) => {
    void context.queryClient.query(datasourcesQuery()).catch(() => undefined)
    void context.queryClient.query(agentInfoQuery()).catch(() => undefined)
    const latest = latestDashboardQuery(context.queryClient, params.dashboardId)
    if (deps.version === undefined) {
      await context.queryClient.query({ ...latest, staleTime: "static" })
      return
    }
    await Promise.all([
      context.queryClient.query({
        ...dashboardVersionQuery(params.dashboardId, deps.version),
        staleTime: "static",
      }),
      context.queryClient.query({ ...latest, staleTime: "static" }),
    ])
  },
  remountDeps: ({ params }) => ({ dashboardId: params.dashboardId }),
  pendingComponent: DashboardPageSkeleton,
  errorComponent: ({ error, reset }) => {
    if (
      error instanceof ApiError &&
      (error.status === 404 || error.status === 400)
    ) {
      return <DashboardNotFound />
    }
    return <DashboardRouteError error={error} reset={reset} />
  },
  component: DashboardRoute,
})

function DashboardRouteError({
  error,
  reset,
}: {
  error: unknown
  reset: () => void
}) {
  const router = useRouter()
  const { version } = useDashboardSearch()
  const [retrying, setRetrying] = useState(false)
  return (
    <DashboardLoadError
      title={
        version === undefined
          ? "Could not load the dashboard"
          : `Could not load version ${version}`
      }
      error={error}
      retrying={retrying}
      onRetry={() => {
        setRetrying(true)
        reset()
        void router.invalidate().finally(() => setRetrying(false))
      }}
    />
  )
}

function DashboardRoute() {
  const { dashboardId, slug } = Route.useParams()
  const navigate = Route.useNavigate()
  const queryClient = useQueryClient()
  useRecordView(dashboardId)
  const title = useQuery(latestDashboardQuery(queryClient, dashboardId)).data
    ?.dashboard.title
  useRecordRecent("dashboard", dashboardId, title)
  useEffect(() => {
    if (title === undefined) return
    const canonical = dashboardLink(dashboardId, title)
    if (canonical.params.slug === slug) return
    void navigate({ ...canonical, search: true, hash: true, replace: true })
  }, [navigate, dashboardId, slug, title])
  return <DashboardPage dashboardId={dashboardId} />
}
