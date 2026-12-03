import { useEffect, useRef, useState } from "react"
import {
  CopyIcon,
  EllipsisIcon,
  LayoutDashboardIcon,
  NotebookTextIcon,
} from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { AddPanelToDashboard } from "@/dashboards/add-panel-to-dashboard"
import type { Finding } from "@/findings/queries"
import { AddToObservationPanel } from "@/observations/add-to-observation-panel"
import type { DataPanel } from "@/spec"

import type { EvidenceItem } from "./claims-model"
import { firstQueryText, slotPanel } from "./evidence-rail-model"
import { useRailStore } from "./rail-store"

type Target = "dashboard" | "observation" | null

async function copyQuery(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success("Copied the query")
  } catch {
    toast.error("Could not copy the query")
  }
}

export function EvidenceActions({
  panel,
  item,
  finding,
}: {
  panel: DataPanel
  item: EvidenceItem
  finding: Finding
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState<Target>(null)
  const hold = useRailStore((state) => state.hold)
  const release = useRailStore((state) => state.release)
  const query = firstQueryText(panel)

  useEffect(() => {
    if (open === null) return
    hold()
    return release
  }, [open, hold, release])

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              ref={trigger}
              variant="ghost"
              size="icon-xs"
              aria-label={`Evidence actions: ${item.label} ${item.title}`}
              className="ml-auto text-muted-foreground"
            />
          }
        >
          <EllipsisIcon aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-max">
          {query === null ? null : (
            <DropdownMenuItem onClick={() => void copyQuery(query)}>
              <CopyIcon aria-hidden="true" />
              Copy query
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onClick={() => setOpen("dashboard")}>
            <LayoutDashboardIcon aria-hidden="true" />
            Add to dashboard…
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => setOpen("observation")}>
            <NotebookTextIcon aria-hidden="true" />
            Add to observation…
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {open === "dashboard" ? (
        <AddPanelToDashboard
          idBase="evidence"
          defaultTitle={item.title}
          description="Adds this evidence as a full-width panel under the dashboard's last row, as a new version. The panel shows the dashboard's time range, not the answer's."
          summary="Add a panel from the evidence of an answer"
          panelFor={(slot) => slotPanel(panel, slot)}
          onClose={() => setOpen(null)}
          trigger={trigger}
        />
      ) : null}
      {open === "observation" ? (
        <AddToObservationPanel
          panel={slotPanel(panel, { id: "evidence", y: 0, title: item.title })}
          from={item.from}
          to={item.to}
          defaultObservationId={finding.observation_id ?? undefined}
          onClose={() => setOpen(null)}
          trigger={trigger}
        />
      ) : null}
    </>
  )
}
