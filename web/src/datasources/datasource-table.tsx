import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { LoaderCircleIcon } from "lucide-react"
import { useRef, type ReactElement } from "react"
import { toast } from "sonner"

import { loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { StatusLabel } from "@/components/status-label"
import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { TruncatedText } from "@/components/data-grid/truncated-text"
import { useWidth } from "@/components/data-grid/use-width"
import { Button, buttonVariants } from "@/components/ui/button"
import { Pager } from "@/components/pager"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  defaultPageSize,
  offsetPageState,
  searchPageSize,
  type PageSize,
} from "@/lib/paging"
import { logsLink, metricsLink, tracesLink } from "@/lib/links"
import { cn } from "@/lib/utils"

import { AudienceBadge } from "./audience-badge"
import { RemoveDatasourceButton } from "./remove-datasource"

import {
  exploreTargets,
  rowLabel,
  sourceLabel,
  statusExplanation,
  statusOf,
  typeLabel,
  usageLabel,
} from "./format"
import type { DatasourcesSearch } from "./datasources-search"
import {
  datasourcePageQuery,
  datasourcesQuery,
  useRecheckDatasource,
  type DatasourceStatus,
} from "./queries"

function datasourceId(datasource: DatasourceStatus): string {
  return datasource.uid
}

const actionsWidth = 292
const compactActionsWidth = 200
const compactBelow = 860
const usedByShownFrom = 970
const checkedShownFrom = 1070

type Props = {
  search: DatasourcesSearch
  onEdit: (uid: string, trigger: HTMLElement) => void
}

export function DatasourceTable({ search, onEdit }: Props) {
  const page = search.page ?? 1
  const pageSize = search.page_size ?? defaultPageSize
  const datasources = useQuery({
    ...datasourcePageQuery(page, pageSize),
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
  })
  const everyDatasource = useQuery(datasourcesQuery())
  const recheck = useRecheckDatasource()

  const listed = everyDatasource.data ?? datasources.data?.datasources ?? []

  function runRecheck(datasource: DatasourceStatus) {
    const label = rowLabel(datasource, listed)
    recheck.mutate(datasource.uid, {
      onSuccess: (status) => {
        const { text } = statusOf(status)
        if (status.healthy) toast.success(`${label}: ${text}`)
        else toast.error(`${label}: ${text}`)
      },
      onError: (error) =>
        toast.error(`Could not recheck ${label}: ${error.message}`),
    })
  }

  if (datasources.status === "pending") {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        {[0, 1, 2].map((index) => (
          <Skeleton key={index} className="h-5 w-full" />
        ))}
      </div>
    )
  }

  if (datasources.data === undefined) {
    return (
      <LoadProblem
        title="Could not load datasources"
        detail={loadProblemText(datasources.error)}
        retrying={datasources.isFetching}
        onRetry={() => void datasources.refetch()}
      />
    )
  }

  if (datasources.data.total_count === 0) {
    return (
      <div className="rounded-card border px-4 py-10 text-center">
        <h2 className="text-sm font-semibold">No datasources yet</h2>
        <p className="text-[13px] text-muted-foreground">
          Add one to let dashboards and the agent query your data.
        </p>
      </div>
    )
  }

  return (
    <DatasourceGrid
      datasources={datasources.data.datasources}
      listed={listed}
      pager={
        <DatasourcePager
          page={page}
          pageSize={pageSize}
          total={datasources.data.total_count}
          busy={datasources.isFetching}
        />
      }
      recheck={recheck}
      onRecheck={runRecheck}
      onEdit={onEdit}
    />
  )
}

function DatasourceGrid({
  datasources,
  listed,
  pager,
  recheck,
  onRecheck,
  onEdit,
}: {
  datasources: readonly DatasourceStatus[]
  listed: readonly DatasourceStatus[]
  pager: ReactElement
  recheck: ReturnType<typeof useRecheckDatasource>
  onRecheck: (datasource: DatasourceStatus) => void
  onEdit: Props["onEdit"]
}) {
  const gridRef = useRef<HTMLDivElement>(null)
  const width = useWidth(gridRef, true)
  const compact = width > 0 && width < compactBelow
  const columns: DataGridColumn<DatasourceStatus>[] = [
    {
      id: "name",
      header: "Name",
      minWidth: 150,
      flex: 1,
      autoHeight: true,
      cell: (datasource) => (
        <div className="min-w-0 py-2">
          <DatasourceName datasource={datasource} />
        </div>
      ),
    },
    {
      id: "type",
      header: "Type",
      minWidth: 160,
      autoHeight: true,
      cell: (datasource) => (
        <div className="flex flex-col py-2">
          <span>{typeLabel(datasource.type)}</span>
          <span className="text-xs text-muted-foreground">
            {sourceLabel(datasource.source)}
          </span>
        </div>
      ),
    },
    {
      id: "status",
      header: "Status",
      status: true,
      minWidth: 240,
      flex: 4,
      autoHeight: true,
      cell: (datasource) => {
        const { tone, text, advice } = statusOf(datasource)
        const explanation = statusExplanation(datasource.detail, advice)
        return (
          <div className="flex min-w-0 flex-col gap-0.5 py-2">
            <div className="flex min-w-0">
              <StatusLabel tone={tone}>
                <TruncatedText>{text}</TruncatedText>
              </StatusLabel>
            </div>
            {explanation === "" ? null : (
              <StatusExplanation text={explanation} />
            )}
          </div>
        )
      },
    },
    {
      id: "usedBy",
      header: "Used by",
      minWidth: 120,
      hideBelow: usedByShownFrom,
      cell: (datasource) => (
        <span className="text-muted-foreground">
          {usageLabel(datasource.dashboard_count)}
        </span>
      ),
    },
    {
      id: "checked",
      header: "Checked",
      align: "right",
      minWidth: 100,
      hideBelow: checkedShownFrom,
      cell: (datasource) => (
        <span className="text-muted-foreground">
          <RelativeTime iso={datasource.checked_at} />
        </span>
      ),
    },
    {
      id: "actions",
      header: "Actions",
      action: true,
      align: "right",
      width: compact ? compactActionsWidth : actionsWidth,
      autoHeight: true,
      cell: (datasource) => (
        <div className="flex flex-wrap justify-end gap-1.5 py-1.5">
          <RecheckButton
            label={rowLabel(datasource, listed)}
            pending={recheck.isPending && recheck.variables === datasource.uid}
            onRecheck={() => onRecheck(datasource)}
          />
          <ExploreLinks
            datasource={datasource}
            label={rowLabel(datasource, listed)}
          />
          {datasource.source === "app" ? (
            <>
              <Button
                variant="outline"
                size="xs"
                aria-label={`Edit ${rowLabel(datasource, listed)}`}
                onClick={(event) => onEdit(datasource.uid, event.currentTarget)}
              >
                Edit
              </Button>
              <RemoveDatasourceButton
                datasource={datasource}
                label={rowLabel(datasource, listed)}
              />
            </>
          ) : null}
        </div>
      ),
    },
  ]

  return (
    <DataGrid
      ref={gridRef}
      label="Datasources"
      rows={datasources}
      columns={columns}
      rowId={datasourceId}
      rowAttributes={(datasource) => ({ "data-uid": datasource.uid })}
      pager={pager}
    />
  )
}

function StatusExplanation({ text }: { text: string }) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span
            tabIndex={0}
            className="line-clamp-2 rounded-control pl-[19px] text-xs wrap-anywhere text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring narrow:line-clamp-none"
          />
        }
      >
        {text}
      </TooltipTrigger>
      <TooltipContent>{text}</TooltipContent>
    </Tooltip>
  )
}

function DatasourcePager({
  page,
  pageSize,
  total,
  busy,
}: {
  page: number
  pageSize: PageSize
  total: number
  busy: boolean
}) {
  return (
    <Pager
      state={offsetPageState({ page, pageSize, total })}
      noun="datasources"
      qualifier=""
      busy={busy}
      navigation={{
        kind: "links",
        search: (nextPage, nextSize) => ({
          ...(nextPage > 1 ? { page: nextPage } : {}),
          ...(searchPageSize(nextSize) === undefined
            ? {}
            : { page_size: nextSize }),
        }),
      }}
    />
  )
}

function DatasourceName({ datasource }: { datasource: DatasourceStatus }) {
  if (datasource.name === datasource.uid) {
    return (
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-mono text-xs font-medium wrap-anywhere">
          {datasource.uid}
        </span>
        <AudienceBadge datasource={datasource} />
      </div>
    )
  }
  return (
    <div className="flex min-w-0 flex-col">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="min-w-0 font-medium wrap-break-word">
          {datasource.name}
        </span>
        <AudienceBadge datasource={datasource} />
      </div>
      <span className="font-mono text-xs font-normal wrap-anywhere text-muted-foreground">
        {datasource.uid}
      </span>
    </div>
  )
}

function RecheckButton({
  label,
  pending,
  onRecheck,
}: {
  label: string
  pending: boolean
  onRecheck: () => void
}) {
  return (
    <Button
      variant="outline"
      size="xs"
      disabled={pending}
      aria-busy={pending}
      aria-label={`Recheck ${label}`}
      onClick={onRecheck}
    >
      {pending ? (
        <LoaderCircleIcon
          aria-hidden="true"
          className="motion-safe:animate-spin"
        />
      ) : null}
      Recheck
    </Button>
  )
}

const exploreLinkClass = cn(buttonVariants({ variant: "outline", size: "xs" }))

function ExploreLinks({
  datasource,
  label,
}: {
  datasource: DatasourceStatus
  label: string
}) {
  const targets = exploreTargets(datasource.type)
  if (targets.length === 0) return null
  return (
    <>
      {targets.includes("logs") ? (
        <Link
          {...logsLink(datasource.uid)}
          aria-label={`Explore logs in ${label}`}
          className={exploreLinkClass}
        >
          Explore logs
        </Link>
      ) : null}
      {targets.includes("traces") ? (
        <Link
          {...tracesLink(datasource.uid)}
          aria-label={`Search traces in ${label}`}
          className={exploreLinkClass}
        >
          Search traces
        </Link>
      ) : null}
      {targets.includes("metrics") ? (
        <Link
          {...metricsLink(datasource.uid)}
          aria-label={`Explore metrics in ${label}`}
          className={exploreLinkClass}
        >
          Explore metrics
        </Link>
      ) : null}
    </>
  )
}
