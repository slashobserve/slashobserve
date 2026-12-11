import { useQuery, useQueryClient } from "@tanstack/react-query"
import {
  Link,
  useNavigate,
  useRouteContext,
  useSearch,
} from "@tanstack/react-router"

import { loadProblemText, problemText } from "@/api/errors"
import { savedAgentKeys } from "@/api/keys"
import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { EmptyState } from "@/components/empty-state"
import { LoadProblem } from "@/components/load-problem"
import { Pager } from "@/components/pager"
import { RelativeTime } from "@/components/relative-time"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { offsetPageState, pagingOf, pagingSearch } from "@/lib/paging"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"
import { toast } from "sonner"

import { a2aSummary } from "./a2a"
import { DescribePanel } from "./describe-panel"
import {
  everySavedAgentQuery,
  savedAgentProblems,
  savedAgentsPageQuery,
  usePauseAllSavedAgents,
  useResumeAllSavedAgents,
  type SavedAgent,
} from "./queries"
import { RunNowButton } from "./run-now-button"
import { useDescribe } from "./use-describe"
import {
  budgetText,
  mayDo,
  monthText,
  SavedAgentStatus,
  savedAgentLink,
} from "./state"

const noAgents: SavedAgent[] = []

function rowId(row: SavedAgent): string {
  return row.id
}

const columns: DataGridColumn<SavedAgent>[] = [
  {
    id: "name",
    header: "Agent",
    minWidth: 200,
    flex: 1.5,
    autoHeight: true,
    cell: (row) => (
      <span className="flex flex-col py-2">
        <Link
          {...savedAgentLink(row.id)}
          className="font-medium wrap-anywhere no-underline hover:underline"
        >
          {row.name}
        </Link>
        <span className="text-xs text-muted-foreground">
          {row.a2a === null
            ? `Acts as ${row.owner.name}`
            : `A2A · ${a2aSummary(row.a2a)}`}
        </span>
      </span>
    ),
  },
  {
    id: "state",
    header: "State",
    minWidth: 200,
    flex: 1,
    cell: (row) => <SavedAgentStatus state={row.state} />,
  },
  {
    id: "budget",
    header: "Budget per run",
    width: 150,
    cell: (row) => (
      <span className="text-muted-foreground">
        {row.a2a === null ? budgetText(row.cost_cap_usd) : "Its own"}
      </span>
    ),
  },
  {
    id: "month",
    header: "Spend this month",
    width: 170,
    cell: (row) => (
      <span className="text-muted-foreground">
        {row.a2a === null
          ? monthText(row.spent_this_month_usd, row.monthly_cap_usd)
          : "Its own"}
      </span>
    ),
  },
  {
    id: "actions",
    header: "Actions",
    action: true,
    align: "right",
    width: 130,
    cell: (row) => (mayDo(row, "run") ? <RunNowButton agent={row} /> : null),
  },
]

function AdminPause() {
  const { principal } = useRouteContext({ from: "/_authed" })
  const agents = useQuery(everySavedAgentQuery()).data ?? noAgents
  const pauseAll = usePauseAllSavedAgents()
  const resumeAll = useResumeAllSavedAgents()
  const isAdmin = roleAtLeast(principal.role, "admin")
  const held = agents.filter((a) => a.state === "paused_admin")
  const canPause = agents.some(
    (a) => a.state === "active" || a.state === "paused_budget"
  )
  const fail = (error: unknown) =>
    toast.error(problemText(error, savedAgentProblems))
  const since = held.reduce(
    (latest, a) => (a.state_changed_at > latest ? a.state_changed_at : latest),
    ""
  )
  return (
    <div className="mb-3 flex flex-col gap-3">
      {held.length === 0 ? null : (
        <Alert>
          <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
            <span>
              {held.length === 1
                ? "1 saved agent is paused by an Admin"
                : `${held.length} saved agents are paused by an Admin`}{" "}
              since <RelativeTime iso={since} />. No trigger wakes them until an
              Admin resumes them all; people can still run one by hand.
            </span>
            {isAdmin ? (
              <Button
                variant="outline"
                size="sm"
                disabled={resumeAll.isPending}
                onClick={() => resumeAll.mutate(undefined, { onError: fail })}
              >
                Resume all
              </Button>
            ) : null}
          </AlertDescription>
        </Alert>
      )}
      {isAdmin && canPause ? (
        <div className="flex justify-end">
          <Button
            variant="outline"
            size="sm"
            disabled={pauseAll.isPending}
            onClick={() => pauseAll.mutate(undefined, { onError: fail })}
          >
            Pause all
          </Button>
        </div>
      ) : null}
    </div>
  )
}

export function NewAgentLink() {
  const { principal } = useRouteContext({ from: "/_authed" })
  if (!roleAtLeast(principal.role, "editor")) return null
  return (
    <Link to="/agents/new" className={cn(buttonVariants())}>
      New agent
    </Link>
  )
}

function FirstAgent() {
  const session = useDescribe()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  return (
    <div className="flex flex-col gap-4 rounded-card border p-6">
      <div className="flex flex-col gap-1">
        <h2 className="text-13 font-medium">No saved agents yet</h2>
        <p className="text-13 text-muted-foreground">
          Describe the first one. You get a draft and a backtest before it runs.
        </p>
      </div>
      <DescribePanel
        session={session}
        examples
        onEdit={(draft) => {
          queryClient.setQueryData(savedAgentKeys.draftHandoff, draft)
          void navigate({ to: "/agents/new" })
        }}
      />
    </div>
  )
}

export function SavedAgentsTab() {
  const { principal } = useRouteContext({ from: "/_authed" })
  const { page, pageSize } = pagingOf(
    useSearch({ from: "/_authed/_shell/agents/" })
  )
  const query = useQuery(savedAgentsPageQuery(page, pageSize))
  const agents = query.data?.saved_agents
  const total = query.data?.total_count ?? 0
  if (agents === undefined) {
    if (query.isError) {
      return (
        <LoadProblem
          title="Could not load the saved agents"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <Skeleton aria-busy="true" className="h-28 rounded-card" />
  }
  if (total === 0) {
    if (roleAtLeast(principal.role, "editor")) return <FirstAgent />
    return (
      <EmptyState framed title="No saved agents yet" action={<NewAgentLink />}>
        A saved agent watches part of your data and writes what it finds into
        its own observation. It runs when you press Run now.
      </EmptyState>
    )
  }
  return (
    <>
      <AdminPause />
      <DataGrid
        label="Saved agents"
        rows={agents}
        columns={columns}
        rowId={rowId}
        pager={
          <Pager
            state={offsetPageState({ page, pageSize, total })}
            noun="saved agents"
            qualifier=""
            busy={query.isFetching}
            navigation={{ kind: "links", search: pagingSearch }}
          />
        }
      />
    </>
  )
}
