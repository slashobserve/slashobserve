import { useQuery } from "@tanstack/react-query"
import { Link, useRouteContext } from "@tanstack/react-router"

import { loadProblemText } from "@/api/errors"
import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { EmptyState } from "@/components/empty-state"
import { LoadProblem } from "@/components/load-problem"
import { buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"

import { savedAgentsQuery, type SavedAgent } from "./queries"
import { RunNowButton } from "./run-now-button"
import { budgetText, mayDo, SavedAgentStatus, savedAgentLink } from "./state"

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
          Acts as {row.owner.name}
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
        {budgetText(row.cost_cap_usd)}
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

export function NewAgentLink() {
  const { principal } = useRouteContext({ from: "/_authed" })
  if (!roleAtLeast(principal.role, "editor")) return null
  return (
    <Link to="/agents/new" className={cn(buttonVariants())}>
      New agent
    </Link>
  )
}

export function SavedAgentsTab() {
  const query = useQuery(savedAgentsQuery())
  const agents = query.data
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
  if (agents.length === 0) {
    return (
      <div className="rounded-card border">
        <EmptyState title="No saved agents yet" action={<NewAgentLink />}>
          A saved agent watches part of your data and writes what it finds into
          its own observation. It runs when you press Run now.
        </EmptyState>
      </div>
    )
  }
  return (
    <DataGrid
      label="Saved agents"
      rows={agents}
      columns={columns}
      rowId={rowId}
    />
  )
}
