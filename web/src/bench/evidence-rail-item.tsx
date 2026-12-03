import { useRef, useState } from "react"
import { Link } from "@tanstack/react-router"
import { CompassIcon, CopyIcon, PinIcon } from "lucide-react"

import type { components } from "@/api/schema.gen"
import { Button, buttonVariants } from "@/components/ui/button"
import { panelBodySize } from "@/dashboards/panel-chrome"
import { EvidencePanel } from "@/findings/evidence-panel"
import { useFindingPanelData, type Finding } from "@/findings/queries"
import { cn } from "@/lib/utils"
import { Sparkline } from "@/panels/stat/sparkline"
import { sparklinePoints } from "@/panels/stat/sparkline-points"
import { headerPx, rowHeightOf, rowHeightPx } from "@/panels/table/table-layout"
import { displayWithDefaults, type DataPanel, type Panel } from "@/spec"

import { EvidenceFigure } from "./claims"
import type { EvidenceItem } from "./claims-model"
import { copyQuery, useExploreTarget } from "./evidence-actions"
import { useChatPins } from "./evidence-context"
import {
  evidenceDataPanel,
  firstQueryText,
  railTableHeight,
  readMeta,
  sparklineSeries,
} from "./evidence-rail-model"
import { PinPanel } from "./pin-panels"

type AgentStep = components["schemas"]["AgentStep"]

const railChartHeight = 200
const sparklineColumns = 48

function tableSizes(panel: DataPanel) {
  const display = displayWithDefaults(
    "table",
    "display" in panel ? panel.display : undefined
  )
  return {
    chrome: 100 - panelBodySize(0, 100).height,
    header: headerPx,
    row: rowHeightPx(rowHeightOf(display)),
  }
}

function EvidenceSparkline({
  findingId,
  panel,
  item,
}: {
  findingId: string
  panel: Panel
  item: EvidenceItem
}) {
  const query = useFindingPanelData({
    findingId,
    panel,
    from: item.from,
    to: item.to,
    maxDataPoints: sparklineColumns,
    enabled: true,
  })
  const points = sparklineSeries(query.data?.frames ?? [])
  if (points.length === 0) return null
  return (
    <span className="block h-6 w-full text-muted-foreground">
      <Sparkline
        line={sparklinePoints(points, sparklineColumns)}
        stroke="currentColor"
        area={false}
      />
    </span>
  )
}

function ItemFooter({
  panel,
  item,
  finding,
  requestId,
  query,
}: {
  panel: DataPanel
  item: EvidenceItem
  finding: Finding
  requestId: string
  query: string | null
}) {
  const explore = useExploreTarget(panel, item)
  const chat = useChatPins()
  const trigger = useRef<HTMLButtonElement>(null)
  const [pinning, setPinning] = useState(false)
  const canPin = chat?.canPin === true
  if (explore === null && query === null && !canPin) return null
  return (
    <div className="flex flex-wrap items-center gap-1">
      {explore === null ? null : (
        <Link
          {...explore}
          className={cn(
            buttonVariants({ variant: "ghost", size: "xs" }),
            "text-muted-foreground"
          )}
        >
          <CompassIcon aria-hidden="true" />
          Open in Explore
        </Link>
      )}
      {query === null ? null : (
        <Button
          type="button"
          variant="ghost"
          size="xs"
          className="text-muted-foreground"
          onClick={() => void copyQuery(query)}
        >
          <CopyIcon aria-hidden="true" />
          Copy query
        </Button>
      )}
      {canPin ? (
        <Button
          ref={trigger}
          type="button"
          variant="ghost"
          size="xs"
          className="text-muted-foreground"
          aria-label={`Pin ${item.label}: ${item.title}`}
          onClick={() => setPinning(true)}
        >
          <PinIcon aria-hidden="true" />
          Pin
        </Button>
      ) : null}
      {pinning ? (
        <PinPanel
          where="dashboard"
          panel={panel}
          item={item}
          finding={finding}
          requestId={requestId}
          onClose={() => setPinning(false)}
          trigger={trigger}
        />
      ) : null}
    </div>
  )
}

export function RailEvidenceItem({
  item,
  requestId,
  finding,
  panel,
  step,
  expanded,
  onExpand,
}: {
  item: EvidenceItem
  requestId: string
  finding: Finding
  panel: Panel | undefined
  step: AgentStep | null
  expanded: boolean
  onExpand: () => void
}) {
  const [showAll, setShowAll] = useState(false)
  const dataPanel =
    panel === undefined ? null : evidenceDataPanel([panel], item.id)
  const query = dataPanel === null ? null : firstQueryText(dataPanel)
  const table = dataPanel?.type === "table"
  const meta = step === null ? null : readMeta(step, table, showAll)
  const rows = step?.query?.rows ?? 0
  const height =
    table && rows > 0
      ? railTableHeight(rows, showAll, tableSizes(dataPanel))
      : railChartHeight

  if (!expanded) {
    return (
      <EvidenceFigure
        item={item}
        requestId={requestId}
        selected={false}
        placement="rail"
        panel={panel}
      >
        <button
          type="button"
          aria-label={`Show ${item.label}: ${item.title}`}
          onClick={onExpand}
          className="flex min-h-6 w-full items-center rounded-control text-left text-xs text-muted-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
        >
          {panel?.type === "timeseries" ? (
            <EvidenceSparkline
              findingId={finding.id}
              panel={panel}
              item={item}
            />
          ) : (
            <span className="px-1">Show the chart</span>
          )}
        </button>
      </EvidenceFigure>
    )
  }

  return (
    <EvidenceFigure
      item={item}
      requestId={requestId}
      selected={false}
      placement="rail"
      panel={panel}
    >
      <div className="flex flex-col gap-2">
        {query === null ? null : (
          <code className="line-clamp-4 rounded-control bg-muted px-2 py-1 font-mono text-xs wrap-anywhere whitespace-pre-wrap">
            {query}
          </code>
        )}
        {meta === null ? null : (
          <p className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted-foreground">
            <span>{meta.text}</span>
            {meta.hiddenRows === null ? null : (
              <button
                type="button"
                onClick={() => setShowAll(true)}
                className="rounded-sm text-foreground underline outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                Show all {meta.hiddenRows}
              </button>
            )}
          </p>
        )}
        {panel === undefined ? null : (
          <EvidencePanel
            findingId={finding.id}
            panel={panel}
            from={item.from}
            to={item.to}
            height={height}
          />
        )}
        {dataPanel === null ? null : (
          <ItemFooter
            panel={dataPanel}
            item={item}
            finding={finding}
            requestId={requestId}
            query={query}
          />
        )}
      </div>
    </EvidenceFigure>
  )
}
