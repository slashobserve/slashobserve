import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useRouteContext } from "@tanstack/react-router"
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react"

import { ApiError, sentence } from "@/api/errors"
import { ScrollPane } from "@/components/scroll-pane"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Skeleton } from "@/components/ui/skeleton"
import { latestDashboardQuery } from "@/dashboards/queries"
import { useDocumentTitle } from "@/lib/document-title"
import { agentZone } from "@/lib/time"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"
import { orderTurns, runningOwnTurnId } from "@/observe/conversation"
import {
  useAgentInfo,
  useObserveRequest,
  type ObserveRequest,
} from "@/observe/queries"
import { requestOrigin } from "@/observe/request-origin"
import { privateChatText, runWords } from "@/observe/run-words"
import { revisionsQuery } from "@/revisions/queries"

import { Composer } from "@/conversation/composer"
import type { RunKind } from "@/conversation/composer-kind"
import {
  defaultKindAfter,
  followUpPlaceholder,
  runHint,
} from "@/conversation/composer-run"
import { ungated } from "@/conversation/delivery"
import type { Opens, Subject } from "@/conversation/send-plan"
import { useComposer } from "@/conversation/use-composer"

import { ExampleChips } from "./example-chips"

import { ChatScope } from "@/bench/chat-scope"
import { draftOf } from "@/bench/scope"
import { EvidenceRail } from "@/bench/evidence-rail"

import { AskAgainButton, useAskInChat } from "./ask-again"
import { useChat } from "./chats-queries"
import { collapsesTurn } from "./collapsed-model"
import { CollapsedRun } from "./collapsed-run"
import { useOpenSent } from "./open-sent"
import { useChatScroll, usePinnedPadding } from "./chat-scroll"
import { QueuedTurnRow } from "./queued-row"
import type { QueuedTurn } from "./queued-turn"
import { RequestNotFound } from "./request-not-found"
import { RequestTurn, type TurnSummary } from "./request-turn"
import { offersFollowUps } from "./turn-model"
import { RetryButton } from "./turn-failure"
import {
  panelChips,
  panelTarget,
  useFocusOnPanel,
  usePanelThings,
  type ChatPanel,
} from "./panel-target"

const stepsLoadedTurns = 3
const titlePromptLength = 60

function isActiveStatus(status: TurnSummary["status"]): boolean {
  return status === "queued" || status === "running"
}

function TurnSkeleton() {
  return (
    <div aria-busy="true" className="flex flex-col gap-[18px]">
      <Skeleton className="h-11 w-2/3 self-end rounded-xl" />
      <div className="flex gap-3">
        <Skeleton className="size-[26px] flex-none rounded-tile" />
        <Skeleton className="h-[172px] flex-1 rounded-card" />
      </div>
    </div>
  )
}

function ConversationSkeleton() {
  return (
    <div className="mx-auto w-full max-w-[820px] pt-2">
      <TurnSkeleton />
    </div>
  )
}

function LoadError({
  message,
  busy,
  onRetry,
}: {
  message: string
  busy: boolean
  onRetry: () => void
}) {
  return (
    <div className="mx-auto w-full max-w-[820px]">
      <Alert variant="destructive">
        <AlertTitle>Could not load this request</AlertTitle>
        <AlertDescription>
          <p>{sentence(message)}</p>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <RetryButton busy={busy} onClick={onRetry}>
              Retry
            </RetryButton>
            <Link to="/ask" className="underline underline-offset-4">
              Back to Observe
            </Link>
          </div>
        </AlertDescription>
      </Alert>
    </div>
  )
}

type Turn = { id: string; summary: TurnSummary }

export type ConversationLayout = "page" | "pane"

function PageTitle({ title }: { title: string }) {
  useDocumentTitle(title)
  return null
}

function PageHeading({ heading }: { heading: string }) {
  const title = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    title.current?.focus({ preventScroll: true })
  }, [])
  return (
    <h1 ref={title} tabIndex={-1} className="sr-only outline-none">
      {heading}
    </h1>
  )
}

function PaneHeading({ requestId }: { requestId: string }) {
  return (
    <div className="flex w-full items-center justify-between gap-2 pb-2">
      <h2 className="text-sm font-semibold">Chat</h2>
      <Link
        to="/c/$requestId"
        params={{ requestId }}
        className="rounded-sm text-xs text-muted-foreground underline outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        Open the chat page
      </Link>
    </div>
  )
}

type ComposerState = {
  active: boolean
  defaultKind: RunKind
  replaying: boolean
  afterFinding: boolean
  scoped: boolean
  queued: boolean
}

function ConversationComposer({
  chatId,
  subject,
  dashboardTitle,
  panel,
  state,
  runningRequestId,
  onSent,
}: {
  chatId: string | null
  subject: Subject | null
  dashboardTitle: string | undefined
  panel: ChatPanel | null
  state: ComposerState
  runningRequestId: string | undefined
  onSent: (request: ObserveRequest, opens: Opens) => Promise<void>
}) {
  const narrow = useNarrow()
  const dashboardId = subject?.kind === "dashboard" ? subject.id : null
  const contextChips = [
    ...(dashboardTitle === undefined || dashboardId === null
      ? []
      : [
          {
            id: "dashboard",
            label: `Dashboard: ${dashboardTitle}`,
            covers: { kind: "dashboard" as const, id: dashboardId },
          },
        ]),
    ...panelChips(panel),
  ]
  const model = useComposer({
    subject,
    place: { kind: "chat", chatId },
    target: panelTarget(panel),
    contextChips,
    gate: ungated,
    runningRequestId,
    defaultKind: state.defaultKind,
    queues: state.active,
    onSent: (sent) =>
      sent.via === "chat" ? onSent(sent.request, sent.opens) : undefined,
  })
  useFocusOnPanel(panel, model.field)
  const things = usePanelThings(dashboardId)
  const hint = runHint(state.active, state.queued)
  const about =
    subject?.kind === "dashboard" || subject?.kind === "observation"
      ? subject.kind
      : null
  return (
    <Composer
      model={model}
      size="full"
      rows={2}
      run={hint === null ? undefined : { hint }}
      contextChips={contextChips}
      things={things}
      placeholder={followUpPlaceholder({
        active: state.active,
        kind: model.command === null ? model.kind : null,
        about,
        dashboardTitle,
        replaying: state.replaying,
        afterFinding: state.afterFinding,
        scoped: state.scoped,
        narrow,
        queued: state.queued,
      })}
    />
  )
}

type ViewProps = {
  requestId: string
  layout: ConversationLayout
  chatId: string | null
  subject: Subject | null
  dashboardTitle: string | undefined
  turns: Turn[]
  ready: boolean
  historyFailed: boolean
  retryHistory: () => void
  historyBusy: boolean
  readOnly: boolean
  panel: ChatPanel | null
  scope: Scope | null | undefined
  queued: QueuedTurn | null
  onSent: (request: ObserveRequest) => void
}

type Scope = NonNullable<ReturnType<typeof useChat>["data"]>["chat"]["scope"]

function PinnedScope({ children }: { children: ReactNode }) {
  const bar = useRef<HTMLDivElement>(null)
  usePinnedPadding(bar)
  return (
    <div
      ref={bar}
      className="sticky -top-3.5 z-10 -mx-6 self-stretch bg-background narrow:-mx-4 narrow:-mt-3.5"
    >
      {children}
    </div>
  )
}

function ConversationView({
  requestId,
  layout,
  chatId,
  subject,
  dashboardTitle,
  turns,
  ready,
  historyFailed,
  retryHistory,
  historyBusy,
  readOnly,
  panel,
  scope,
  queued,
  onSent,
}: ViewProps) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const agent = useAgentInfo()
  const list = useRef<HTMLDivElement>(null)
  const pane = layout === "pane"
  const [initialTarget, setInitialTarget] = useState<string | null>(null)
  const [earlierOnLoad, setEarlierOnLoad] = useState<ReadonlySet<string>>(
    () => new Set()
  )
  if (ready && initialTarget === null) {
    setEarlierOnLoad(new Set(turns.slice(0, -1).map((turn) => turn.id)))
    const last = turns.at(-1)
    setInitialTarget(
      last?.id === requestId && isActiveStatus(last.summary.status)
        ? ""
        : requestId
    )
  }
  const pinToEnd = useChatScroll(list, initialTarget)

  const first = turns.at(0)
  const heading =
    dashboardTitle ??
    (first === undefined ? "" : (runWords(first.summary) ?? privateChatText))
  const active = turns.some((turn) => isActiveStatus(turn.summary.status))
  const clipped =
    Array.from(heading).length > titlePromptLength
      ? `${Array.from(heading).slice(0, titlePromptLength).join("")}...`
      : heading
  const pageTitle = active
    ? "Observing - SlashObserve"
    : `${clipped} - SlashObserve`
  const runningRequestId = runningOwnTurnId(
    turns.map((turn) => turn.summary),
    principal.id
  )

  function appended(request: ObserveRequest) {
    pinToEnd()
    onSent(request)
  }

  const openSent = useOpenSent(appended)

  function focusList() {
    list.current?.focus({ preventScroll: true })
  }

  const followUp = useAskInChat({
    subject,
    chatId: chatId ?? undefined,
    onSent: openSent,
    afterSent: focusList,
  })

  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set())
  const agentOff = agent.data?.available === false
  const hasDashboard = subject?.kind === "dashboard"
  const latestTurn = turns.at(-1)
  const latestActive =
    latestTurn !== undefined && isActiveStatus(latestTurn.summary.status)
  const replaying = scope?.as_of != null
  const composerState: ComposerState = {
    active: latestActive,
    defaultKind: defaultKindAfter(latestTurn?.summary, replaying),
    replaying,
    afterFinding:
      latestTurn?.summary.kind === "investigate" &&
      latestTurn.summary.status === "succeeded",
    scoped: scope != null,
    queued: queued?.state === "waiting",
  }
  const loadFrom = Math.max(0, turns.length - stepsLoadedTurns)
  const suggestsFollowUps =
    pane &&
    !readOnly &&
    (chatId === null || scope !== undefined) &&
    !agentOff &&
    offersFollowUps({
      turnCount: turns.length,
      latest: latestTurn?.summary,
      viewerId: principal.id,
      aboutDashboard: hasDashboard,
    })

  const transcript = (
    <>
      {pane ? (
        <PaneHeading requestId={requestId} />
      ) : (
        <>
          <PageTitle title={pageTitle} />
          <PageHeading heading={heading} />
          {chatId === null || scope === undefined ? null : (
            <PinnedScope>
              <ChatScope chatId={chatId} scope={scope} editable={!readOnly} />
            </PinnedScope>
          )}
        </>
      )}
      <div
        ref={list}
        role="region"
        aria-label="Conversation"
        tabIndex={-1}
        className={cn(
          "flex w-full flex-1 flex-col gap-[18px] pt-2 pb-6 outline-none",
          !pane && "max-w-[820px]"
        )}
      >
        {historyFailed ? (
          <div className="flex flex-wrap items-center gap-3 text-[13px] text-muted-foreground">
            <span>Earlier messages could not be loaded.</span>
            <RetryButton busy={historyBusy} onClick={retryHistory}>
              Retry
            </RetryButton>
          </div>
        ) : null}
        {initialTarget === null ? (
          <TurnSkeleton />
        ) : (
          turns.map((turn, index) =>
            collapsesTurn(turn.summary, {
              behind: turns.length - 1 - index,
              earlierOnLoad: earlierOnLoad.has(turn.id),
              opened: turn.id === requestId && requestId !== chatId,
              expanded: expanded.has(turn.id),
            }) ? (
              <CollapsedRun
                key={turn.id}
                summary={turn.summary}
                onExpand={() =>
                  setExpanded((current) => new Set(current).add(turn.id))
                }
              />
            ) : (
              <div
                key={turn.id}
                style={
                  index === turns.length - 1
                    ? { viewTransitionName: "chat-prompt" }
                    : undefined
                }
              >
                <RequestTurn
                  summary={turn.summary}
                  dashboardTitle={dashboardTitle}
                  loadSteps={index >= loadFrom || turn.id === requestId}
                  onRetried={appended}
                  buildOnScreen={pane && turn.id === requestId}
                  opensRunsIn={pane ? "build" : "chat"}
                  latest={index === turns.length - 1}
                  about={subject}
                  edit={
                    !readOnly &&
                    chatId !== null &&
                    requestOrigin(turn.summary) === "observe"
                      ? {
                          chatId,
                          subject,
                          disabled: active,
                          onSent: appended,
                        }
                      : undefined
                  }
                  answerActions={
                    !readOnly &&
                    index === turns.length - 1 &&
                    requestOrigin(turn.summary) === "observe" &&
                    turn.summary.requested_by.id === principal.id ? (
                      <AskAgainButton
                        prompt={turn.summary.prompt}
                        subject={subject}
                        chatId={chatId ?? undefined}
                        disabled={active}
                        onSent={openSent}
                        afterSent={focusList}
                      />
                    ) : undefined
                  }
                />
              </div>
            )
          )
        )}
        {queued === null || chatId === null || readOnly ? null : (
          <QueuedTurnRow chatId={chatId} queued={queued} />
        )}
      </div>
    </>
  )

  return (
    <EvidenceRail turns={turns} enabled={!pane}>
      <div
        className={cn(
          "flex flex-col items-center",
          pane ? "min-h-0 flex-1" : "min-h-full"
        )}
      >
        {pane ? (
          <ScrollPane className="flex w-full flex-1 flex-col">
            {transcript}
          </ScrollPane>
        ) : (
          transcript
        )}
        {readOnly ? null : (
          <div
            style={{ viewTransitionName: "chat-composer" }}
            className={cn(
              "w-full bg-background pt-2",
              pane
                ? "flex-none pb-1"
                : "sticky -bottom-7 -mb-7 max-w-[820px] pb-2.5 narrow:-mx-4 narrow:w-[calc(100%+2rem)] narrow:max-w-none narrow:border-t narrow:px-4"
            )}
          >
            {suggestsFollowUps ? (
              <div className="pb-2">
                <ExampleChips
                  questionsOnly
                  label="Suggested follow-ups"
                  scope={
                    scope === undefined
                      ? undefined
                      : draftOf(scope, agentZone(undefined))
                  }
                  disabled={followUp.pending}
                  onChoose={(example) => void followUp.ask(example.prompt)}
                />
              </div>
            ) : null}
            <ConversationComposer
              chatId={chatId}
              subject={subject}
              dashboardTitle={dashboardTitle}
              panel={panel}
              state={composerState}
              runningRequestId={runningRequestId}
              onSent={openSent}
            />
          </div>
        )}
      </div>
    </EvidenceRail>
  )
}

function subjectOf(
  about:
    { dashboard_id: string | null; observation_id: string | null } | undefined
): Subject | null {
  if (about?.dashboard_id != null) {
    return { kind: "dashboard", id: about.dashboard_id }
  }
  if (about?.observation_id != null) {
    return { kind: "observation", id: about.observation_id }
  }
  return null
}

export function Conversation({
  requestId,
  layout,
  asks = true,
  panel = null,
  onSent,
}: {
  requestId: string
  layout: ConversationLayout
  asks?: boolean
  panel?: ChatPanel | null
  onSent?: (request: ObserveRequest) => void
}) {
  const queryClient = useQueryClient()
  const root = useObserveRequest(requestId)
  const [sent, setSent] = useState<ObserveRequest[]>([])
  const chatId = root.data?.chat_id ?? undefined
  const readsChat = chatId !== undefined
  const chat = useChat(chatId)
  const subject = subjectOf(
    readsChat
      ? chat.data?.chat
      : { dashboard_id: root.data?.dashboard_id ?? null, observation_id: null }
  )
  const dashboardId = subject?.kind === "dashboard" ? subject.id : null
  const readOnly =
    root.data?.read_only === true || root.data?.redacted === true || !asks
  const readsDashboard = dashboardId !== null && !readOnly
  const revisions = useQuery({
    ...revisionsQuery(dashboardId ?? ""),
    enabled: readsDashboard && !readsChat,
  })
  const latest = useQuery({
    ...latestDashboardQuery(queryClient, dashboardId ?? ""),
    enabled: readsDashboard,
  })

  const history = readsChat ? chat.data?.turns : revisions.data

  const turns = useMemo<Turn[]>(() => {
    if (root.data === undefined) return []
    const summaries = new Map<string, TurnSummary>()
    for (const request of sent) summaries.set(request.id, request)
    for (const turn of history ?? []) summaries.set(turn.id, turn)
    summaries.set(requestId, root.data)
    const known = [...summaries.values()]
    const ids = orderTurns(requestId, known)
    return ids.flatMap((id) => {
      const summary = summaries.get(id)
      return summary === undefined ? [] : [{ id, summary }]
    })
  }, [root.data, history, sent, requestId])

  if (
    root.error instanceof ApiError &&
    (root.error.status === 404 ||
      (root.data === undefined && root.error.status === 400))
  ) {
    return (
      <RequestNotFound
        removed={root.data !== undefined}
        pane={layout === "pane"}
      />
    )
  }

  if (root.data === undefined) {
    if (root.isError) {
      return (
        <LoadError
          message={root.error.message}
          busy={root.isFetching}
          onRetry={() => void root.refetch()}
        />
      )
    }
    return <ConversationSkeleton />
  }

  if (readsChat && chat.data === undefined) {
    return chat.isError ? (
      <LoadError
        message={chat.error.message}
        busy={chat.isFetching}
        onRetry={() => void chat.refetch()}
      />
    ) : (
      <ConversationSkeleton />
    )
  }

  return (
    <ConversationView
      requestId={requestId}
      layout={layout}
      chatId={root.data.chat_id ?? null}
      subject={subject}
      dashboardTitle={latest.data?.dashboard.title}
      turns={turns}
      readOnly={readOnly}
      ready={
        readsChat ||
        !readsDashboard ||
        revisions.data !== undefined ||
        revisions.isError
      }
      historyFailed={
        !readsChat && revisions.isError && revisions.data === undefined
      }
      retryHistory={() => void revisions.refetch()}
      historyBusy={revisions.isFetching}
      panel={panel}
      scope={chat.data?.chat.scope}
      queued={chat.data?.chat.queued_turn ?? null}
      onSent={(request) => {
        setSent((previous) => [...previous, request])
        onSent?.(request)
      }}
    />
  )
}
