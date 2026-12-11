import type { ReactElement } from "react"
import { Link } from "@tanstack/react-router"

import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { SavedAgentStatus, savedAgentLink } from "@/studio/state"

import type { AgentListItem } from "./queries"

function rowId(row: AgentListItem): string {
  return row.id
}

const columns: DataGridColumn<AgentListItem>[] = [
  {
    id: "agent",
    header: "Agent",
    minWidth: 200,
    flex: 1.5,
    autoHeight: true,
    cell: (row) => (
      <span className="py-2">
        <Link
          {...savedAgentLink(row.id)}
          className="font-medium wrap-anywhere no-underline hover:underline"
        >
          {row.name}
        </Link>
      </span>
    ),
  },
  {
    id: "owner",
    header: "Added by",
    minWidth: 160,
    flex: 1,
    cell: (row) => (
      <span className="text-muted-foreground">{row.owner?.name ?? ""}</span>
    ),
  },
  {
    id: "state",
    header: "State",
    minWidth: 160,
    cell: (row) => <SavedAgentStatus state={row.state} />,
  },
]

type Props = {
  rows: readonly AgentListItem[]
  empty: boolean
  onAdd: (() => void) | null
  pager: ReactElement
}

export function A2ATable({ rows, empty, onAdd, pager }: Props) {
  if (empty) {
    return (
      <EmptyState
        framed
        title="No A2A agents yet"
        action={
          onAdd === null ? undefined : (
            <Button variant="outline" size="sm" onClick={onAdd}>
              Add an A2A agent
            </Button>
          )
        }
      >
        An A2A agent runs on its own service. An Admin adds one from its agent
        card.
      </EmptyState>
    )
  }
  return (
    <DataGrid
      label="A2A agents"
      rows={rows}
      columns={columns}
      rowId={rowId}
      pager={pager}
    />
  )
}
