import { useState, type ReactNode } from "react"
import { skipToken, useQuery } from "@tanstack/react-query"
import {
  ArrowLeftIcon,
  EllipsisIcon,
  Maximize2Icon,
  PanelRightIcon,
  XIcon,
} from "lucide-react"

import { loadProblemText } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import { useRailStore } from "@/bench/rail-store"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { Button, buttonVariants } from "@/components/ui/button"
import { Count } from "@/components/ui/count"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { cn } from "@/lib/utils"
import type { ObserveRequest } from "@/observe/queries"
import { PhoneHeader } from "@/shell/phone-header"
import { TopRowActions } from "@/shell/top-row-actions"
import { TopRowLead } from "@/shell/top-row-lead"
import { TopRowTitle, topRowTitleClass } from "@/shell/top-row-title"

import { PlaceLink, type ThreadPlace } from "./thread-place"
import { QueuedLine, ThreadFeed } from "./thread-feed"
import { ThreadComposer } from "./thread-composer"
import {
  ResolveButton,
  ThreadActionButtons,
  useThreadControls,
  type ThreadControls,
} from "./thread-controls"
import { ThreadEvidence } from "./thread-evidence"
import {
  queuedFollowUpFor,
  runAtText,
  tabCounts,
  type QueuedFollowUp,
  threadStatusLine,
  threadTitle,
  threadWorking,
  type ThreadTab,
} from "./thread-model"
import { StepList } from "./thread-steps"
import { useThread, type ThreadState } from "./use-thread"

type Placement = "pane" | "centre" | "phone"

export type PanelToggle = {
  label: string
  shown: boolean
  onToggle: () => void
}

type ViewProps = {
  chatId: string
  threadId: string
  placement: Placement
  place: ThreadPlace
  parentLabel: string
  onClose?: () => void
  headingId?: string
  panel?: PanelToggle | undefined
  wake?: ((request: ObserveRequest | undefined) => ReactNode) | undefined
}

const tabLabels: Record<ThreadTab, string> = {
  thread: "Thread",
  steps: "Steps",
  evidence: "Evidence",
}

function tabsOf(placement: Placement): readonly ThreadTab[] {
  return placement === "centre"
    ? ["thread", "steps", "evidence"]
    : ["thread", "evidence"]
}

function ThreadMissing({
  state,
  threadId,
}: {
  state: ThreadState
  threadId: string
}) {
  const { query } = state
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title="Could not load this thread"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  if (query.isPending || query.hasNextPage) {
    return (
      <div aria-busy="true" className="pt-4">
        <Skeleton className="h-24 w-full rounded-card" />
      </div>
    )
  }
  return (
    <p data-thread={threadId} className="pt-4 text-sm">
      Thread not found
    </p>
  )
}

function Dock({
  placement,
  children,
}: {
  placement: Placement
  children: ReactNode
}) {
  return placement === "pane" ? (
    <div className="flex-none px-4 pb-4">{children}</div>
  ) : (
    <ComposerDock>{children}</ComposerDock>
  )
}

function ThreadTabsBody({
  chatId,
  threadId,
  placement,
  state,
  controls,
  tab,
  onTab,
  wake,
}: {
  wake: ReactNode
  chatId: string
  threadId: string
  placement: Placement
  state: ThreadState
  controls: ThreadControls
  tab: ThreadTab
  onTab: (tab: ThreadTab) => void
}) {
  const { request, runId } = state
  const counts = tabCounts(
    state.root?.thread?.replies ?? state.posted.length,
    request
  )
  const queued = useQuery<QueuedFollowUp | null>({
    queryKey: chatKeys.threadQueued(chatId, threadId),
    queryFn: skipToken,
    initialData: null,
  }).data
  const waiting = queuedFollowUpFor(queued, request)
  const pick = useRailStore((store) => store.pick)
  const cite = (evidenceId: string) => {
    if (runId !== null) pick(runId, evidenceId)
    onTab("evidence")
  }
  const centre = placement === "centre"
  const gutter = placement === "pane" ? "px-5" : ""
  return (
    <>
      <Tabs
        value={tab}
        onValueChange={(next) => {
          const found = tabsOf(placement).find((entry) => entry === next)
          if (found !== undefined) onTab(found)
        }}
        className="min-h-0 flex-1 gap-0"
      >
        <TabsList
          className={cn(
            placement === "phone" ? "w-full" : "self-start",
            placement === "pane" && "mx-5 mb-2.5"
          )}
        >
          {tabsOf(placement).map((entry) => (
            <TabsTrigger
              key={entry}
              value={entry}
              className={placement === "phone" ? "flex-1" : undefined}
            >
              {tabLabels[entry]}
              {counts[entry] > 0 ? (
                <Count value={counts[entry]} selected={tab === entry} />
              ) : null}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent
          value="thread"
          className={cn("min-h-0 flex-1 overflow-auto py-2", gutter)}
        >
          {wake}
          <ThreadFeed
            chatId={chatId}
            threadId={threadId}
            state={state}
            queued={waiting}
            onCite={cite}
            onRerun={controls.afterRerun}
          />
        </TabsContent>
        {centre ? (
          <TabsContent value="steps" className="min-h-0 flex-1 overflow-auto">
            {request === undefined ? null : <StepList request={request} />}
            {waiting === null ? null : <QueuedLine followUp={waiting} />}
          </TabsContent>
        ) : null}
        <TabsContent
          value="evidence"
          className={cn("min-h-0 flex-1 overflow-auto py-2", gutter)}
        >
          {request === undefined ? null : <ThreadEvidence request={request} />}
        </TabsContent>
      </Tabs>
      {state.readOnly ? null : (
        <Dock placement={placement}>
          <ThreadComposer
            chatId={chatId}
            threadId={threadId}
            state={state}
            size={centre ? "full" : "line"}
            placeholder={
              centre
                ? threadWorking(request)
                  ? "Reply, or add something for the agent to check"
                  : "Reply in this run"
                : "Reply in this thread"
            }
          />
        </Dock>
      )}
    </>
  )
}

function PaneHeader({
  headingId,
  title,
  subtitle,
  controls,
  place,
  onClose,
}: {
  headingId: string | undefined
  title: string
  subtitle: string
  controls: ThreadControls
  place: ThreadPlace
  onClose: (() => void) | undefined
}) {
  return (
    <header className="flex h-[50px] flex-none items-center gap-2 pr-3 pl-5">
      <div className="min-w-0 flex-1">
        <h2 id={headingId} className="truncate text-sm font-semibold">
          {title}
        </h2>
        <p className="truncate text-xs text-muted-foreground">{subtitle}</p>
      </div>
      <ResolveButton controls={controls} size="sm" />
      {place.kind === "agent" ? null : (
        <PlaceLink
          place={place}
          to="expand"
          aria-label="Open as a page"
          title="Open as a page"
          className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
        >
          <Maximize2Icon aria-hidden="true" />
        </PlaceLink>
      )}
      {onClose === undefined ? null : (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close thread"
          title="Close thread"
          onClick={onClose}
        >
          <XIcon aria-hidden="true" />
        </Button>
      )}
    </header>
  )
}

function CentreHeader({
  state,
  place,
  parentLabel,
  controls,
  panel,
}: {
  state: ThreadState
  place: ThreadPlace
  parentLabel: string
  controls: ThreadControls
  panel: PanelToggle | undefined
}) {
  const { root, request } = state
  const at = root === undefined ? "" : runAtText(root, request)
  return (
    <>
      <TopRowLead>
        <PlaceLink
          place={place}
          to="back"
          aria-label={`Back to ${parentLabel}`}
          className={cn(
            buttonVariants({ variant: "ghost", size: "icon-xs" }),
            "mr-1 -ml-1.5"
          )}
        >
          <ArrowLeftIcon aria-hidden="true" />
        </PlaceLink>
      </TopRowLead>
      <TopRowTitle>
        <PlaceLink
          place={place}
          to="parent"
          className="shrink-0 rounded-control text-13 text-muted-foreground no-underline outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          {parentLabel}
        </PlaceLink>
        <span aria-hidden="true" className="shrink-0 text-muted-foreground">
          /
        </span>
        <span aria-current="page" className={topRowTitleClass}>
          {at}
        </span>
      </TopRowTitle>
      <TopRowActions>
        <ThreadActionButtons request={request} controls={controls} />
        {panel === undefined ? null : (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-pressed={panel.shown}
            aria-label={`${panel.label} panel, ${panel.shown ? "shown" : "hidden"}`}
            className={cn(panel.shown && "bg-muted")}
            onClick={panel.onToggle}
          >
            <PanelRightIcon aria-hidden="true" />
            {panel.label}
          </Button>
        )}
      </TopRowActions>
    </>
  )
}

function PhoneBar({
  place,
  parentLabel,
  controls,
}: {
  place: ThreadPlace
  parentLabel: string
  controls: ThreadControls
}) {
  const { actions } = controls
  return (
    <PhoneHeader>
      <header className="sticky top-0 z-10 hidden h-[52px] flex-none items-center gap-1 border-b bg-background px-2 narrow:flex">
        <PlaceLink
          place={place}
          to="back"
          aria-label="Back to the chat"
          className={buttonVariants({ variant: "ghost", size: "icon-touch" })}
        >
          <ArrowLeftIcon aria-hidden="true" className="size-5" />
        </PlaceLink>
        <div className="min-w-0 flex-1">
          <div className="text-[15px] font-semibold">Thread</div>
          <div className="truncate text-xs text-muted-foreground">
            in {parentLabel}
          </div>
        </div>
        {actions.resolve || actions.reopen ? (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button variant="ghost" size="icon-touch" aria-label="More" />
              }
            >
              <EllipsisIcon aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-max">
              <DropdownMenuItem
                onClick={actions.resolve ? controls.resolve : controls.reopen}
              >
                {actions.resolve ? "Resolve" : "Reopen"}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </header>
    </PhoneHeader>
  )
}

export function ThreadView({
  chatId,
  threadId,
  placement,
  place,
  parentLabel,
  onClose,
  headingId,
  panel,
  wake,
}: ViewProps) {
  const state = useThread(chatId, threadId)
  const controls = useThreadControls(chatId, threadId, state)
  const [tab, setTab] = useState<ThreadTab>("thread")
  const { root, request } = state
  const body: ReactNode =
    root === undefined ? (
      <ThreadMissing state={state} threadId={threadId} />
    ) : (
      <ThreadTabsBody
        chatId={chatId}
        threadId={threadId}
        placement={placement}
        state={state}
        controls={controls}
        tab={tab}
        onTab={setTab}
        wake={placement === "centre" ? wake?.(request) : null}
      />
    )
  if (placement === "pane") {
    return (
      <>
        <PaneHeader
          headingId={headingId}
          title="Thread"
          subtitle={root === undefined ? "" : threadTitle(root)}
          controls={controls}
          place={place}
          onClose={onClose}
        />
        {body}
      </>
    )
  }
  if (placement === "phone") {
    return (
      <>
        <PhoneBar place={place} parentLabel={parentLabel} controls={controls} />
        <div className="flex min-h-full flex-col">{body}</div>
      </>
    )
  }
  return (
    <div className="mx-auto flex min-h-full w-full max-w-[820px] flex-col">
      <CentreHeader
        state={state}
        place={place}
        parentLabel={parentLabel}
        controls={controls}
        panel={panel}
      />
      {root === undefined ? null : (
        <div className="py-1 pb-2">
          <p className="flex items-center gap-2 text-xs text-muted-foreground">
            {threadWorking(request) ? (
              <span
                aria-hidden="true"
                className="size-2 flex-none rounded-full bg-primary motion-safe:animate-pulse"
              />
            ) : null}
            {threadStatusLine(root, request)}
          </p>
          <h1 className="mt-1 mb-3 text-xl leading-[1.3] font-semibold">
            {threadTitle(root)}
          </h1>
        </div>
      )}
      {body}
    </div>
  )
}
