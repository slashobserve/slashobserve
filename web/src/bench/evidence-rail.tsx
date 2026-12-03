import {
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react"
import { useQueries } from "@tanstack/react-query"
import { PanelRightIcon } from "lucide-react"

import { useViewportWidth } from "@/activity/activity-store"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { EvidencePanel } from "@/findings/evidence-panel"
import { evidencePanels, type Finding } from "@/findings/queries"
import { closeInboxIfOpen, useInboxPanelOpen } from "@/inbox/inbox-panel-store"
import { observeRequestQuery } from "@/observe/queries"
import { privateChatText, runWords } from "@/observe/run-words"
import { usePromptPanel } from "@/prompts/prompt-panel-store"
import { SidePanel } from "@/shell/side-panel"
import { useSidebarStore } from "@/shell/sidebar-store"
import { TopRowActions } from "@/shell/top-row-actions"
import { useFoldedByWidth } from "@/shell/use-folded"
import { useHistoryPanel } from "@/chat/history-store"
import { mayHaveFinding } from "@/chat/turn-model"

import { EvidenceFigure } from "./claims"
import { evidenceItems } from "./claims-model"
import {
  EvidenceRailContext,
  RunEvidenceContext,
  type RailRoute,
} from "./evidence-context"
import {
  railDocks,
  railFigureId,
  railRun,
  shownSidebarWidth,
} from "./evidence-rail-model"
import { useRailStore } from "./rail-store"

const railChartHeight = 200
const runTitleLength = 60

type RailTurn = {
  id: string
  summary: {
    status: "queued" | "running" | "succeeded" | "failed"
    kind?: "build" | "investigate" | undefined
    result_kind: Parameters<typeof mayHaveFinding>[0]["result_kind"]
    prompt: string
    redacted: boolean
  }
}

type RunWithEvidence = {
  id: string
  title: string
  finding: Finding
  evidence: number
}

// SidePanel focuses its heading when it mounts, and the rail mounts by itself
// when an answer with evidence arrives, so it hands focus back to where it was.
const focusWhereItIs: RefObject<HTMLElement | null> = {
  get current() {
    const active = document.activeElement
    return active instanceof HTMLElement ? active : null
  },
}

function useRailDocks(): boolean {
  const viewport = useViewportWidth()
  const folded = useFoldedByWidth()
  const width = useSidebarStore((state) => state.width)
  const collapsed = useSidebarStore((state) => state.collapsed)
  return railDocks(viewport, shownSidebarWidth({ width, collapsed, folded }))
}

function clipped(text: string): string {
  const chars = Array.from(text)
  return chars.length > runTitleLength
    ? `${chars.slice(0, runTitleLength - 1).join("")}…`
    : text
}

function revealInRail(elementId: string) {
  requestAnimationFrame(() => {
    const element = document.getElementById(elementId)
    if (element === null) return
    element.scrollIntoView({ block: "nearest" })
    element.focus({ preventScroll: true })
  })
}

function RunPicker({
  runs,
  value,
}: {
  runs: readonly RunWithEvidence[]
  value: string
}) {
  const pick = useRailStore((state) => state.pick)
  const items = runs.map((run) => ({
    value: run.id,
    label: clipped(run.title),
  }))
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next) => {
        if (next !== null) pick(next, null)
      }}
    >
      <SelectTrigger size="sm" aria-label="Answer" className="w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function RailPanel({
  run,
  runs,
  hidden,
  focusHeading,
  trigger,
}: {
  run: RunWithEvidence
  runs: readonly RunWithEvidence[]
  hidden: boolean
  focusHeading: boolean
  trigger: RefObject<HTMLButtonElement | null>
}) {
  const setClosed = useRailStore((state) => state.setClosed)
  const { finding } = run
  const items = useMemo(() => evidenceItems(finding), [finding])
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const value = useMemo(
    () => ({ requestId: run.id, finding, panels }),
    [run.id, finding, panels]
  )
  const count = items.length
  return (
    <SidePanel
      title="Evidence"
      panelKey="evidence-rail"
      description={`${count} ${count === 1 ? "piece" : "pieces"} of evidence behind ${runs.length > 1 ? "the answer you picked" : "the answer"}.`}
      hidden={hidden}
      {...(focusHeading ? {} : { initialFocus: focusWhereItIs })}
      trigger={trigger}
      onClose={() => setClosed(true)}
    >
      {runs.length > 1 ? (
        <RunPicker runs={runs} value={run.id} />
      ) : (
        <p className="line-clamp-2 text-[13px] wrap-anywhere text-muted-foreground">
          {run.title}
        </p>
      )}
      <RunEvidenceContext value={value}>
        <ol aria-label="Evidence" className="flex flex-col gap-5">
          {items.map((item, index) => {
            const panel = panels[index]
            return (
              <li key={item.id}>
                <EvidenceFigure
                  item={item}
                  requestId={run.id}
                  selected={false}
                  placement="rail"
                  panel={panel}
                >
                  {panel === undefined ? null : (
                    <EvidencePanel
                      findingId={finding.id}
                      panel={panel}
                      from={item.from}
                      to={item.to}
                      height={railChartHeight}
                    />
                  )}
                </EvidenceFigure>
              </li>
            )
          })}
        </ol>
      </RunEvidenceContext>
    </SidePanel>
  )
}

export function EvidenceRail({
  turns,
  enabled,
  children,
}: {
  turns: readonly RailTurn[]
  enabled: boolean
  children: ReactNode
}) {
  const candidates = enabled
    ? turns.filter(
        (turn) =>
          turn.summary.status === "succeeded" &&
          !turn.summary.redacted &&
          mayHaveFinding(turn.summary)
      )
    : []
  const results = useQueries({
    queries: candidates.map((turn) => ({
      ...observeRequestQuery(turn.id),
      staleTime: 60_000,
    })),
  })
  const runs: RunWithEvidence[] = candidates.flatMap((turn, index) => {
    const finding = results[index]?.data?.finding
    if (finding == null) return []
    return [
      {
        id: turn.id,
        title: runWords(turn.summary) ?? privateChatText,
        finding,
        evidence: finding.evidence.length,
      },
    ]
  })
  const docks = useRailDocks()
  const closed = useRailStore((state) => state.closed)
  const setClosed = useRailStore((state) => state.setClosed)
  const pickedRun = useRailStore((state) => state.picked?.runId ?? null)
  const pickInStore = useRailStore((state) => state.pick)
  const holding = useRailStore((state) => state.holds > 0)
  const historyOpen = useHistoryPanel((state) => state.open)
  const setHistoryOpen = useHistoryPanel((state) => state.setOpen)
  const promptOpen = usePromptPanel((state) => state.target !== null)
  const inboxOpen = useInboxPanelOpen()
  const trigger = useRef<HTMLButtonElement>(null)
  const [focusHeading, setFocusHeading] = useState(false)
  const run = railRun(runs, pickedRun)
  const offered = enabled && docks && run !== null
  const docked = offered && !closed

  const route = useMemo<RailRoute>(
    () => ({
      docked,
      pick: (runId, evidenceId) => {
        setHistoryOpen(false)
        closeInboxIfOpen()
        pickInStore(runId, evidenceId)
        revealInRail(railFigureId(runId, evidenceId))
      },
    }),
    [docked, setHistoryOpen, pickInStore]
  )

  return (
    <EvidenceRailContext value={route}>
      {children}
      {offered ? (
        <TopRowActions>
          <Button
            ref={trigger}
            variant="ghost"
            size="sm"
            className="h-[30px] gap-1.5 text-[13px]"
            aria-pressed={!closed && !historyOpen}
            onClick={() => {
              if (!closed && historyOpen) {
                setHistoryOpen(false)
                return
              }
              setFocusHeading(closed)
              if (closed) setHistoryOpen(false)
              setClosed(!closed)
            }}
          >
            <PanelRightIcon aria-hidden="true" />
            Evidence
          </Button>
        </TopRowActions>
      ) : null}
      {run !== null && docked && !inboxOpen ? (
        <RailPanel
          run={run}
          runs={runs.filter((item) => item.evidence > 0)}
          hidden={historyOpen || promptOpen || holding}
          focusHeading={focusHeading}
          trigger={trigger}
        />
      ) : null}
    </EvidenceRailContext>
  )
}
