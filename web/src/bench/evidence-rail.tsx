import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react"
import { useQueries, useQuery } from "@tanstack/react-query"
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { isOneOf } from "@/lib/parse"
import { SidePanel } from "@/shell/side-panel"
import { useSidebarStore } from "@/shell/sidebar-store"
import { TopRowActions } from "@/shell/top-row-actions"
import { useFoldedByWidth } from "@/shell/use-folded"
import { useAskInChat } from "@/chat/ask-again"
import { useChat } from "@/chat/chats-queries"
import { useHistoryPanel } from "@/chat/history-store"
import { mayHaveFinding } from "@/chat/turn-model"
import type { Subject } from "@/conversation/send-plan"

import { EvidenceFigure, RuledOut } from "./claims"
import { evidenceItems, type EvidenceItem } from "./claims-model"
import {
  ChatPinsContext,
  EvidenceRailContext,
  RunEvidenceContext,
  type ChatPins,
  type RailRoute,
} from "./evidence-context"
import {
  railDocks,
  railFigureId,
  railRun,
  shownSidebarWidth,
} from "./evidence-rail-model"
import { PinLine } from "./pin-lines"
import { pinnedEntries } from "./pin-model"
import { chatPinsQuery, type EvidencePin } from "./pin-queries"
import { railTabs, useRailStore } from "./rail-store"

const railChartHeight = 200
const runTitleLength = 60
const noPins: readonly EvidencePin[] = []

const tabTriggerClass =
  "h-auto flex-none gap-1 rounded-none border-0 border-b-2 border-transparent px-0 pb-2 text-[13px] font-medium text-muted-foreground -mb-px after:hidden data-active:border-foreground data-active:text-foreground dark:data-active:border-foreground dark:group-data-[variant=line]/tabs-list:data-active:border-foreground"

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

function TabCount({ count }: { count: number }) {
  return <span className="font-normal text-muted-foreground">{count}</span>
}

function PinnedItem({
  item,
  onShow,
}: {
  item: EvidenceItem | null
  onShow: () => void
}) {
  if (item === null) {
    return <span className="text-muted-foreground">Evidence of an answer</span>
  }
  return (
    <button
      type="button"
      onClick={onShow}
      className="flex min-w-0 items-baseline gap-2 rounded-sm text-left outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span className="font-mono text-xs font-medium">{item.label}</span>
      <span className="min-w-0 wrap-anywhere">{item.title}</span>
    </button>
  )
}

function PinnedList({
  pins,
  runs,
}: {
  pins: readonly EvidencePin[]
  runs: readonly RunWithEvidence[]
}) {
  const pick = useRailStore((state) => state.pick)
  const items = useMemo(
    () => new Map(runs.map((run) => [run.id, evidenceItems(run.finding)])),
    [runs]
  )
  const entries = pinnedEntries(pins, (requestId) => items.get(requestId))
  if (entries.length === 0) {
    return (
      <p className="text-[13px] text-muted-foreground">
        Nothing from this chat is pinned yet. Pin a chart from its menu, and it
        is listed here with where it went.
      </p>
    )
  }
  return (
    <ul aria-label="Pinned evidence" className="flex flex-col gap-3">
      {entries.map(({ pin, item }) => (
        <li key={pin.id} className="flex flex-col gap-0.5 text-[13px]">
          <PinnedItem
            item={item}
            onShow={() => {
              if (item === null) return
              pick(pin.request_id, item.id)
              revealInRail(railFigureId(pin.request_id, item.id))
            }}
          />
          <span className="text-xs text-muted-foreground">
            <PinLine pin={pin} />
          </span>
        </li>
      ))}
    </ul>
  )
}

function RailPanel({
  run,
  runs,
  pins,
  hidden,
  focusHeading,
  trigger,
}: {
  run: RunWithEvidence
  runs: readonly RunWithEvidence[]
  pins: readonly EvidencePin[]
  hidden: boolean
  focusHeading: boolean
  trigger: RefObject<HTMLButtonElement | null>
}) {
  const setClosed = useRailStore((state) => state.setClosed)
  const chosenTab = useRailStore((state) => state.tab)
  const setTab = useRailStore((state) => state.setTab)
  const { finding } = run
  const items = useMemo(() => evidenceItems(finding), [finding])
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const value = useMemo(
    () => ({ requestId: run.id, finding, panels }),
    [run.id, finding, panels]
  )
  const count = items.length
  const hypotheses = finding.hypotheses?.length ?? 0
  const tab =
    chosenTab === "ledger" && hypotheses === 0 ? "evidence" : chosenTab
  const picker =
    runs.length > 1 ? (
      <RunPicker runs={runs} value={run.id} />
    ) : (
      <p className="line-clamp-2 text-[13px] wrap-anywhere text-muted-foreground">
        {run.title}
      </p>
    )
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
      <Tabs
        value={tab}
        onValueChange={(next) => {
          if (isOneOf(railTabs, next)) setTab(next)
        }}
      >
        <TabsList
          variant="line"
          activateOnFocus
          aria-label="Evidence rail"
          className="mb-1 h-auto w-full justify-start gap-[18px] border-b p-0"
        >
          <TabsTrigger value="evidence" className={tabTriggerClass}>
            Evidence <TabCount count={count} />
          </TabsTrigger>
          {hypotheses === 0 ? null : (
            <TabsTrigger value="ledger" className={tabTriggerClass}>
              Ledger <TabCount count={hypotheses} />
            </TabsTrigger>
          )}
          <TabsTrigger value="pinned" className={tabTriggerClass}>
            Pinned <TabCount count={pins.length} />
          </TabsTrigger>
        </TabsList>
        <RunEvidenceContext value={value}>
          <TabsContent value="evidence" className="flex flex-col gap-4">
            {picker}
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
          </TabsContent>
          {hypotheses === 0 ? null : (
            <TabsContent value="ledger" className="flex flex-col gap-4">
              {picker}
              <RuledOut finding={finding} items={items} onPick={() => {}} />
            </TabsContent>
          )}
        </RunEvidenceContext>
        <TabsContent value="pinned">
          <PinnedList pins={pins} runs={runs} />
        </TabsContent>
      </Tabs>
    </SidePanel>
  )
}

function subjectOf(
  chat:
    { dashboard_id: string | null; observation_id: string | null } | undefined
): Subject | null {
  if (chat?.dashboard_id != null) {
    return { kind: "dashboard", id: chat.dashboard_id }
  }
  if (chat?.observation_id != null) {
    return { kind: "observation", id: chat.observation_id }
  }
  return null
}

function useChatPinsValue(turns: readonly RailTurn[]): ChatPins | null {
  const first = turns[0]
  const root = useQuery({
    ...observeRequestQuery(first?.id ?? ""),
    enabled: first !== undefined,
    staleTime: 60_000,
  })
  const chatId = root.data?.chat_id ?? null
  const chat = useChat(chatId ?? undefined).data?.chat
  const pins = useQuery({
    ...chatPinsQuery(chatId ?? ""),
    enabled: chatId !== null,
  }).data
  const owner = chat?.read_only === false
  const active = turns.some(
    (turn) =>
      turn.summary.status === "queued" || turn.summary.status === "running"
  )
  const sent = useRef(false)
  const asker = useAskInChat({
    subject: subjectOf(chat),
    chatId: chatId ?? undefined,
    onSent: () => {
      sent.current = true
    },
  })
  const askable = owner && !active && !asker.pending
  const askInChat = useRef(asker.ask)
  useEffect(() => {
    askInChat.current = asker.ask
  })
  return useMemo(() => {
    if (chatId === null) return null
    return {
      chatId,
      pins: pins ?? noPins,
      canPin: owner,
      ask: askable
        ? async (prompt: string) => {
            sent.current = false
            await askInChat.current(prompt)
            return sent.current
          }
        : null,
    }
  }, [chatId, pins, owner, askable])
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
  const chatPins = useChatPinsValue(turns)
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
      <ChatPinsContext value={chatPins}>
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
            pins={chatPins?.pins ?? noPins}
            hidden={historyOpen || promptOpen || holding}
            focusHeading={focusHeading}
            trigger={trigger}
          />
        ) : null}
      </ChatPinsContext>
    </EvidenceRailContext>
  )
}
