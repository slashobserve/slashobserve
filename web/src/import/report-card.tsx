import { useId, useState } from "react"
import { Link } from "@tanstack/react-router"

import { StatusLabel } from "@/components/status-label"
import { Badge } from "@/components/ui/badge"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { importedFilter } from "@/health/health-labels"
import { isOneOf } from "@/lib/parse"
import { cn } from "@/lib/utils"

import { BlockList } from "./block-list"
import {
  filterCounts,
  filterLines,
  initialFilter,
  reportFilters,
  reportHint,
  statusLabel,
  type ImportReport,
  type ReportFilter,
} from "./report"

const filterIds = reportFilters.map((item) => item.id)

const triggerClass =
  "h-7 flex-none gap-1.5 rounded-control px-3 text-[13px] font-medium text-muted-foreground hover:text-foreground data-active:bg-muted data-active:text-foreground dark:data-active:border-transparent dark:data-active:bg-muted"

type Props = {
  report: ImportReport
  imported: boolean
  busy: boolean
}

export function ReportCard({ report, imported, busy }: Props) {
  const [filter, setFilter] = useState<ReportFilter>(() =>
    initialFilter(report)
  )
  const id = useId()
  const [showBlocks, setShowBlocks] = useState(false)
  const hasBlocks = (report.blocks ?? []).length > 0
  const counts = filterCounts(report)
  const lines = filterLines(report, filter)
  const waitsInRepairQueue =
    imported && (report.counts.placeholder > 0 || report.counts.unverified > 0)
  const hint = reportHint(report, imported)

  return (
    <section
      aria-labelledby={`${id}-title`}
      aria-busy={busy || undefined}
      className="rounded-card border bg-background"
    >
      <Tabs
        value={filter}
        onValueChange={(next) => {
          if (isOneOf(filterIds, next)) setFilter(next)
        }}
        className="gap-0"
      >
        <div className="flex flex-wrap items-center justify-between gap-2.5 border-b px-3.5 py-3">
          <h2 id={`${id}-title`} className="text-sm font-semibold">
            Import report
          </h2>
          <TabsList
            activateOnFocus
            aria-label="Filter panels"
            className="h-auto max-w-full justify-start gap-1 overflow-x-auto bg-transparent p-0"
          >
            {reportFilters.map((item) => (
              <TabsTrigger
                key={item.id}
                value={item.id}
                className={triggerClass}
              >
                {item.label}{" "}
                <Badge
                  variant={counts[item.id] === 0 ? "outline" : "secondary"}
                  className={cn(
                    "tabular-nums",
                    counts[item.id] === 0 && "text-muted-foreground"
                  )}
                >
                  {counts[item.id]}
                </Badge>
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
        {imported ? null : (
          <p className="border-b px-3.5 py-2.5 text-xs text-muted-foreground">
            {hint}
          </p>
        )}
        <TabsContent value={filter}>
          {lines.length === 0 ? (
            <p className="border-b px-3.5 py-3 text-xs text-muted-foreground">
              Nothing in this group.
            </p>
          ) : (
            <ul>
              {lines.map((line) => {
                const label = statusLabel(line.status)
                return (
                  <li
                    key={line.key}
                    className="flex gap-3 border-b px-3.5 py-3"
                  >
                    <span className="w-28 flex-none text-[13px]">
                      <StatusLabel tone={label.tone}>{label.text}</StatusLabel>
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-[3px]">
                      <span className="text-[13px] font-medium">
                        {line.title}
                        {line.subtitle ? (
                          <span className="ml-1 text-xs font-normal text-muted-foreground">
                            {line.subtitle}
                          </span>
                        ) : null}
                      </span>
                      {line.reasons.map((reason, index) => (
                        <span
                          key={index}
                          className="text-xs text-muted-foreground"
                        >
                          {reason}
                        </span>
                      ))}
                      {line.paths ? (
                        <span className="font-mono text-[11px] break-words text-muted-foreground">
                          {line.paths}
                        </span>
                      ) : null}
                    </span>
                  </li>
                )
              })}
            </ul>
          )}
        </TabsContent>
      </Tabs>
      {hasBlocks ? (
        <div className="border-b px-3.5 py-3">
          <button
            type="button"
            aria-expanded={showBlocks}
            aria-controls={`${id}-blocks`}
            className="rounded-sm text-xs text-muted-foreground underline outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            onClick={() => setShowBlocks((open) => !open)}
          >
            {showBlocks
              ? "Hide every option"
              : "Show every option, block by block"}
          </button>
          {showBlocks ? (
            <div id={`${id}-blocks`} className="mt-2">
              <BlockList report={report} />
            </div>
          ) : null}
        </div>
      ) : null}
      {imported && hint ? (
        <p className="px-3.5 py-3 text-xs text-muted-foreground">{hint}</p>
      ) : null}
      {waitsInRepairQueue ? (
        <p className="flex flex-wrap items-baseline gap-x-2 border-t px-3.5 py-3 text-xs text-muted-foreground">
          Placeholders and unverified panels wait in the repair queue on
          Dashboards.
          <Link
            to="/dashboards"
            search={{ kind: importedFilter }}
            className="text-[13px] font-medium text-foreground hover:text-muted-foreground"
          >
            Open the repair queue
          </Link>
        </p>
      ) : null}
    </section>
  )
}
