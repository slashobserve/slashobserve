import { useContext, useId, useRef, useState, type RefObject } from "react"
import { PanelRightIcon, SearchIcon, TargetIcon, XIcon } from "lucide-react"
import { createPortal } from "react-dom"

import { useActivityStore, usePanelLayout } from "@/activity/activity-store"
import type { components } from "@/api/schema.gen"
import { useHistoryPanel } from "@/chat/history-store"
import { DockPanel } from "@/components/dock/dock-panel"
import { RelativeTime } from "@/components/relative-time"
import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { useDatasources } from "@/datasources/queries"
import { useInboxPanelOpen } from "@/inbox/inbox-panel-store"
import { cn } from "@/lib/utils"
import { Sparkline } from "@/panels/stat/sparkline"
import { sparklinePoints } from "@/panels/stat/sparkline-points"
import { usePromptPanel } from "@/prompts/prompt-panel-store"
import { PanelHostContext } from "@/shell/side-panel"
import { TopRowActions } from "@/shell/top-row-actions"

import { datasourcesInScope, healthOf, type ScopeDraft } from "./scope"
import { movePrompts, moveSpark, moveTone, type MoveTone } from "./start-model"

type SignalMove = components["schemas"]["SignalMove"]
type Start = (kind: "ask" | "investigate", prompt: string) => void
type RailTab = "changed" | "datasources"

const toneClass: Record<MoveTone, string> = {
  critical: "bg-status-critical-container text-status-critical",
  warning: "bg-status-warning-container text-status-warning",
  none: "bg-muted text-muted-foreground",
}

const sparkColumns = 60

function MoveSparkline({ move }: { move: SignalMove }) {
  const spark = moveSpark(move)
  if (spark === null) return null
  return (
    <span className="relative block h-11 w-full py-1 text-series-2">
      <Sparkline
        line={sparklinePoints(spark.points, sparkColumns)}
        stroke="currentColor"
        area={false}
      />
      {spark.since === null ? null : (
        <span
          aria-hidden="true"
          className="absolute inset-y-1 border-l border-dashed border-foreground"
          style={{ left: `${(spark.since * 100).toFixed(2)}%` }}
        />
      )}
    </span>
  )
}

export function MoveCard({
  move,
  zone,
  pending,
  onStart,
}: {
  move: SignalMove
  zone: string
  pending: boolean
  onStart: Start
}) {
  const prompts = movePrompts(move, zone)
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-start gap-2 text-[13px]">
        <span className="min-w-0 flex-1 wrap-anywhere">
          <span className="font-mono text-xs font-semibold">
            {move.service}
          </span>{" "}
          {move.label}
        </span>
        <span
          className={cn(
            "flex-none rounded-chip px-1.5 py-px text-xs",
            toneClass[moveTone(move)]
          )}
        >
          {move.change}
        </span>
      </div>
      <MoveSparkline move={move} />
      <div className="flex gap-1.5">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="narrow:h-11"
          aria-label={`Investigate: ${prompts.investigate}`}
          disabled={pending}
          onClick={() => onStart("investigate", prompts.investigate)}
        >
          <TargetIcon aria-hidden="true" />
          Investigate
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="narrow:h-11"
          aria-label={`Ask: ${prompts.ask}`}
          disabled={pending}
          onClick={() => onStart("ask", prompts.ask)}
        >
          <SearchIcon aria-hidden="true" />
          Ask
        </Button>
      </div>
    </div>
  )
}

function DatasourceList({ scope }: { scope: ScopeDraft }) {
  const datasources = datasourcesInScope(scope, useDatasources().data ?? [])
  if (datasources.length === 0) {
    return (
      <p className="px-4 py-3 text-[13px] text-muted-foreground">
        No datasource is in this scope.
      </p>
    )
  }
  return (
    <ul aria-label="Datasources" className="flex flex-col divide-y">
      {datasources.map((datasource) => {
        const health = healthOf(datasource)
        return (
          <li
            key={datasource.uid}
            className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 text-[13px]"
          >
            <span className="min-w-0 flex-1 wrap-anywhere">
              <span className="font-mono text-xs font-semibold">
                {datasource.name}
              </span>{" "}
              <span className="text-muted-foreground">{datasource.type}</span>
            </span>
            <StatusLabel tone={health.tone}>{health.word}</StatusLabel>
            <span className="text-xs text-muted-foreground">
              <RelativeTime iso={datasource.checked_at} />
            </span>
          </li>
        )
      })}
    </ul>
  )
}

function TabCount({ count }: { count: number }) {
  return (
    <span className="text-[11px] font-normal text-muted-foreground">
      {count}
    </span>
  )
}

const triggerClass =
  "h-11 flex-none rounded-none px-0 text-[13px] font-medium text-muted-foreground hover:text-foreground data-active:text-foreground group-data-horizontal/tabs:after:bottom-0"

function RailPanel({
  scope,
  moves,
  caption,
  reading,
  pending,
  hidden,
  trigger,
  onStart,
  onClose,
}: {
  scope: ScopeDraft
  moves: readonly SignalMove[]
  caption: string
  reading: boolean
  pending: boolean
  hidden: boolean
  trigger: RefObject<HTMLButtonElement | null>
  onStart: Start
  onClose: () => void
}) {
  const host = useContext(PanelHostContext)
  const layout = usePanelLayout()
  const setPanelWidth = useActivityStore((state) => state.setPanelWidth)
  const headingId = useId()
  const [tab, setTab] = useState<RailTab>("changed")
  const inScope = datasourcesInScope(scope, useDatasources().data ?? []).length
  if (!host) return null
  return createPortal(
    <DockPanel
      panelKey="start-rail"
      labelledBy={headingId}
      width={layout.width}
      bounds={layout.bounds}
      onWidthChange={setPanelWidth}
      stacked={layout.stacked}
      hidden={hidden}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          onClose()
          trigger.current?.focus()
        }
      }}
    >
      <Tabs
        value={tab}
        onValueChange={(next: RailTab) => setTab(next)}
        className="min-h-0 flex-1 gap-0"
      >
        <div
          data-slot="dock-header"
          className="visible flex flex-none items-center justify-between gap-2 border-b pr-3 pl-4"
        >
          <h2 id={headingId} className="sr-only">
            What is happening in this scope
          </h2>
          <TabsList
            variant="line"
            aria-label="Scope signals"
            className="h-11 gap-5 p-0 group-data-horizontal/tabs:h-11"
          >
            <TabsTrigger value="changed" className={triggerClass}>
              Changed <TabCount count={moves.length} />
            </TabsTrigger>
            <TabsTrigger value="datasources" className={triggerClass}>
              Datasources <TabCount count={inScope} />
            </TabsTrigger>
          </TabsList>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Close the rail"
            onClick={() => {
              onClose()
              trigger.current?.focus()
            }}
          >
            <XIcon aria-hidden="true" className="size-[15px]" />
          </Button>
        </div>
        <TabsContent
          value="changed"
          className="flex min-h-0 flex-1 flex-col overflow-auto"
        >
          <p className="border-b px-4 py-3 text-xs text-muted-foreground">
            {caption}
          </p>
          {moves.length === 0 ? (
            <p className="px-4 py-3 text-[13px] text-muted-foreground">
              {reading
                ? "Reading the datasources…"
                : "Nothing moved enough to list."}
            </p>
          ) : (
            <ul
              aria-label="What changed"
              className="flex flex-col divide-y border-b"
            >
              {moves.map((move) => (
                <li
                  key={`${move.datasource}:${move.service}:${move.measure}`}
                  className="px-4 py-3.5"
                >
                  <MoveCard
                    move={move}
                    zone={scope.timeZone}
                    pending={pending}
                    onStart={onStart}
                  />
                </li>
              ))}
            </ul>
          )}
        </TabsContent>
        <TabsContent
          value="datasources"
          className="flex min-h-0 flex-1 flex-col overflow-auto"
        >
          <p className="border-b px-4 py-3 text-xs text-muted-foreground">
            The datasources in this scope, with their last health check.
          </p>
          <DatasourceList scope={scope} />
        </TabsContent>
      </Tabs>
    </DockPanel>,
    host
  )
}

export function StartRail({
  scope,
  moves,
  caption,
  reading,
  pending,
  closed,
  covered,
  onStart,
  onClosedChange: setClosed,
  onUncover,
}: {
  scope: ScopeDraft
  moves: readonly SignalMove[]
  caption: string
  reading: boolean
  pending: boolean
  closed: boolean
  covered: boolean
  onStart: Start
  onClosedChange: (closed: boolean) => void
  onUncover: () => void
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  const historyOpen = useHistoryPanel((state) => state.open)
  const setHistoryOpen = useHistoryPanel((state) => state.setOpen)
  const promptOpen = usePromptPanel((state) => state.target !== null)
  const inboxOpen = useInboxPanelOpen()
  return (
    <>
      <TopRowActions>
        <Button
          ref={trigger}
          variant="ghost"
          size="sm"
          className="h-[30px] gap-1.5 text-[13px]"
          aria-pressed={!closed && !historyOpen && !covered}
          onClick={() => {
            if (!closed && (historyOpen || covered)) {
              setHistoryOpen(false)
              onUncover()
              return
            }
            if (closed) {
              setHistoryOpen(false)
              onUncover()
            }
            setClosed(!closed)
          }}
        >
          <PanelRightIcon aria-hidden="true" />
          What changed
        </Button>
      </TopRowActions>
      {closed || inboxOpen ? null : (
        <RailPanel
          scope={scope}
          moves={moves}
          caption={caption}
          reading={reading}
          pending={pending}
          hidden={historyOpen || promptOpen || covered}
          trigger={trigger}
          onStart={onStart}
          onClose={() => setClosed(true)}
        />
      )}
    </>
  )
}
