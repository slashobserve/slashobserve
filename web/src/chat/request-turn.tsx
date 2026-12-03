import { useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import { useMemo, useState, type ReactNode } from "react"
import { toast } from "sonner"

import { AnswerCard } from "@/conversation/answer-card"
import {
  defaultDelivery,
  deliveryGate,
  reviseBlock,
  ungated,
  type Place,
} from "@/conversation/delivery"
import { threadTargetOf, type Subject } from "@/conversation/send-plan"
import { useReviseAnswer } from "@/conversation/use-revise-answer"
import { StatusIcon, StatusLabel } from "@/components/status-label"
import {
  buildStatusText,
  planChangeText,
  type BuildProgress,
} from "@/observe/build"
import { costText, shortRequestId, stepSummary } from "@/observe/conversation"
import {
  isTerminal,
  observeRequestQuery,
  type ObserveRequest,
  stopsPolling,
  useAgentInfo,
  usePollFailures,
} from "@/observe/queries"
import {
  CancelRequestButton,
  ConcludeButton,
  RerunControl,
} from "@/observe/request-actions"
import { requestOrigin, type OriginFields } from "@/observe/request-origin"
import { runPage, sawWorking } from "@/observe/run-page"
import { runWords } from "@/observe/run-words"
import { useRunPageMove } from "@/observe/use-run-page-move"
import { useSettledRefresh } from "@/observe/use-settled-refresh"

import {
  BudgetTrack,
  Ledger,
  QuerySteps,
  RunKindChip,
  StageTrack,
} from "@/bench/run-parts"
import {
  EditRequestButton,
  EditRequestForm,
  type RequestEdit,
} from "@/bench/edit-request"
import { RunProposal } from "@/bench/run-proposal"
import { VersionsStrip } from "@/bench/versions-strip"
import {
  runKindOf,
  runMetaText,
  runStateOf,
  windowText,
} from "@/bench/run-record"
import { RunEvidenceContext } from "@/bench/evidence-context"
import { FindingCard } from "@/findings/finding-card"
import { evidencePanels, type Finding } from "@/findings/queries"

import { AskOnDashboard } from "./ask-on-dashboard"
import { BuildCard } from "./build-card"
import { PromptBubble } from "./prompt-bubble"
import { ResultCard } from "./result-card"
import { RunningFor } from "./run-duration"
import { StepTimeline, type AnswerTarget } from "./step-timeline"
import {
  RetryButton,
  Stalled,
  TurnFailure,
  useOpenNewRun,
  type RunOpens,
} from "./turn-failure"
import {
  mayHaveFinding,
  noFindingText,
  resultFinishedAt,
  showsWorkingRow,
  tookText,
} from "./turn-model"

const reconnectingAfterFailures = 2

export type TurnSummary = OriginFields & {
  id: string
  prompt: string
  redacted: boolean
  investigation: boolean
  status: "queued" | "running" | "succeeded" | "failed"
  state: ObserveRequest["state"]
  result_kind: ObserveRequest["result_kind"]
  allowed_actions: ObserveRequest["allowed_actions"]
  dashboard_id: string | null
  result_version: number | null
  error: string | null
  panel_id: string | null
  requested_by: { id: string; name: string }
  created_at: string
  started_at: string | null
  finished_at: string | null
  failure_code: string | null
  build: BuildProgress | null
  build_saved_at: string | null
  continues_id: string | null
  continued_by: string | null
  retried_by: string | null
  continue_note: string | null
  proposal_id?: string | null | undefined
  from?: string | null
  to?: string | null
}

type Props = {
  summary: TurnSummary
  dashboardTitle?: string | undefined
  loadSteps: boolean
  onRetried: (request: ObserveRequest) => void
  buildOnScreen?: boolean
  opensRunsIn?: RunOpens
  latest?: boolean
  answerActions?: ReactNode
  about?: Subject | null
  edit?: RequestEdit | undefined
}

export function ChatAnswer({
  request,
  finding,
  own,
  about,
  onRevised,
  showToEveryone,
  reviseNote,
  actions,
}: {
  request: ObserveRequest
  finding: Finding
  own: boolean
  about: Subject | null
  onRevised: (next: ObserveRequest) => Promise<void>
  showToEveryone?: boolean
  reviseNote?: string
  actions?: ReactNode
}) {
  const dashboardId = request.dashboard_id
  const revised: Subject | null =
    dashboardId === null ? null : { kind: "dashboard", id: dashboardId }
  const subject = revised ?? about
  const asked: Subject | null =
    request.subject_observation_id === null
      ? subject
      : { kind: "observation", id: request.subject_observation_id }
  const agent = useAgentInfo()
  const mayRevise = own && !request.read_only && revised !== null
  const place: Place = { kind: "chat", chatId: request.chat_id }
  const gate = deliveryGate(
    { ...ungated, agentAvailable: agent.data?.available },
    defaultDelivery(place, "")
  )

  const { revise, pending } = useReviseAnswer({
    subject,
    place,
    revised,
    findingId: finding.id,
    onSent: async (sent) => {
      if (sent.via !== "chat") return
      try {
        await onRevised(sent.request)
      } catch {
        toast.error(
          "The revision was asked for, but the chat could not open it. Reload the page to see it."
        )
      }
    },
  })

  return (
    <AnswerCard
      finding={finding}
      requestId={request.id}
      canSave={own}
      revise={
        mayRevise
          ? {
              onRevise: revise,
              pending,
              blocked: reviseBlock(gate, true),
              note: reviseNote,
              dashboardId: revised.id,
            }
          : undefined
      }
      chatId={request.chat_id ?? undefined}
      actions={actions}
      menu={{
        shareTarget: own && asked !== null ? threadTargetOf(asked) : null,
        homeShare: own && asked === null,
        sharedThreadId: request.shared_thread_id,
        showToEveryone,
        subjectObservationId: request.subject_observation_id,
      }}
    />
  )
}

function RunEvidence({
  requestId,
  finding,
  children,
}: {
  requestId: string
  finding: Finding
  children: ReactNode
}) {
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const value = useMemo(
    () => ({ requestId, finding, panels }),
    [requestId, finding, panels]
  )
  return <RunEvidenceContext value={value}>{children}</RunEvidenceContext>
}

function isActive(status: TurnSummary["status"]): boolean {
  return status === "queued" || status === "running"
}

export function workingText(
  request: Pick<TurnSummary, "dashboard_id" | "build">,
  dashboardTitle: string | undefined
): string {
  if (dashboardTitle !== undefined) return `Revising ${dashboardTitle}`
  if (request.dashboard_id !== null) return "Revising the dashboard"
  return request.build === null
    ? "Working on your request"
    : "Building the dashboard"
}

function Sender({ summary }: { summary: TurnSummary }) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const own = summary.requested_by.id === principal.id
  const fromDashboard =
    requestOrigin(summary) === "comment" || summary.panel_id !== null
  if (own && !fromDashboard) return null
  return (
    <p className="self-end text-xs text-muted-foreground">
      {own
        ? "Sent from the dashboard"
        : `Sent by ${summary.requested_by.name}${fromDashboard ? " from the dashboard" : ""}`}
    </p>
  )
}

function ContinuedFrom({ summary }: { summary: TurnSummary }) {
  if (summary.continues_id === null) return null
  return (
    <>
      <p className="self-end text-xs text-muted-foreground">
        Continues an earlier run
      </p>
      {summary.continue_note !== null ? (
        <p className="max-w-[80%] self-end text-xs wrap-anywhere whitespace-pre-wrap text-muted-foreground">
          {summary.continue_note}
        </p>
      ) : null}
    </>
  )
}

export function RequestTurn({
  summary,
  dashboardTitle,
  loadSteps,
  onRetried,
  buildOnScreen = false,
  opensRunsIn = "chat",
  latest = true,
  answerActions,
  about = null,
  edit,
}: Props) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const [detailsOpen, setDetailsOpen] = useState(false)
  const [editing, setEditing] = useState(false)
  const query = useQuery({
    ...observeRequestQuery(summary.id),
    enabled:
      isActive(summary.status) ||
      loadSteps ||
      detailsOpen ||
      mayHaveFinding(summary),
  })
  const live = query.data
  const settled = !isActive(summary.status)
  const showLive = live !== undefined && !(settled && !isTerminal(live))
  const request: TurnSummary = showLive ? live : summary
  const readsData = request.kind === "investigate"
  const words = runWords(request)
  const investigates = request.investigation
  const detail = showLive ? live : undefined
  const build = request.build
  const answers = mayHaveFinding(request)
  const answerElementId = `answer-${summary.id}`
  const answerTarget: AnswerTarget | undefined =
    !answers || request.status !== "succeeded" || detail?.finding == null
      ? undefined
      : {
          observationId: detail.finding.observation_id,
          elementId: answerElementId,
        }
  const openNewRun = useOpenNewRun(request, onRetried, opensRunsIn)
  const mayReadBuild =
    request.requested_by.id === principal.id || live?.read_only === true
  const active = isActive(request.status)
  const stalled = active && stopsPolling(query.error)
  const pollFailures = usePollFailures(summary.id)
  const reconnecting =
    active && !stalled && pollFailures >= reconnectingAfterFailures
  const steps = detail?.steps ?? []
  const planChange = planChangeText(steps)
  const savedBuild = request.result_kind === "partial_version"
  const inPane = opensRunsIn === "build"
  const [sawRunWorking, setSawRunWorking] = useState(false)
  if (!sawRunWorking && sawWorking(request)) setSawRunWorking(true)
  useRunPageMove(
    runPage(
      { ...request, chat_id: live?.chat_id, settled: live?.settled },
      {
        own: request.requested_by.id === principal.id,
        place: inPane
          ? { kind: "pane" }
          : { kind: "chat-page", sawWorking: sawRunWorking },
      }
    )
  )

  useSettledRefresh({
    active,
    status: request.status,
    dashboardId: request.dashboard_id,
  })

  const kind = runKindOf(request)
  const state = runStateOf(detail ?? request, kind)
  const usage = detail?.usage ?? null
  const meta = runMetaText({
    steps: steps.length,
    running: active,
    took: tookText(request.started_at, request.finished_at),
    cost: costText(usage?.cost_usd),
    window: detail === undefined ? null : windowText(detail),
  })
  const tracksStages = readsData && usage?.stage !== undefined
  const editable =
    edit !== undefined &&
    !active &&
    words !== null &&
    request.requested_by.id === principal.id
      ? edit
      : undefined
  const stepRange = {
    from: detail?.from ?? null,
    to: detail?.to ?? null,
  }

  return (
    <section
      data-request={summary.id}
      aria-label={`Request ${shortRequestId(summary.id)}`}
      aria-busy={active}
      className="flex scroll-mt-4 flex-col gap-3 rounded-card border px-3.5 py-3"
    >
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[13px]">
        <RunKindChip kind={kind} />
        <StatusLabel tone={state.tone}>{state.word}</StatusLabel>
        {detail === undefined ? null : (
          <span className="ml-auto text-xs text-muted-foreground">{meta}</span>
        )}
      </div>
      <div className="flex flex-col gap-1">
        <Sender summary={request} />
        <ContinuedFrom summary={request} />
        {editing && editable !== undefined && words !== null ? (
          <EditRequestForm
            run={{ kind, dashboardId: request.dashboard_id }}
            prompt={words}
            edit={editable}
            onDone={() => setEditing(false)}
          />
        ) : (
          <PromptBubble prompt={words} variant="title" />
        )}
      </div>
      {tracksStages ? (
        <div className="flex flex-col gap-2.5">
          <StageTrack stage={usage.stage} finished={!active} />
          {active ? <BudgetTrack usage={usage} steps={steps} /> : null}
        </div>
      ) : null}
      {readsData ? <Ledger usage={usage} finished={!active} /> : null}
      <div className="flex">
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          {active ? (
            <div className="flex flex-col gap-2.5">
              {build !== null && !readsData ? (
                <BuildCard
                  request={detail ?? request}
                  build={build}
                  mayReadBuild={mayReadBuild}
                  onContinued={(next) => void openNewRun(next)}
                  compact={buildOnScreen}
                />
              ) : (
                <span className="flex items-center gap-2 text-[13px]">
                  <StatusIcon tone="running" />
                  {detail !== undefined &&
                  (detail.queue_position !== null ||
                    detail.state === "canceling")
                    ? buildStatusText({
                        status: detail.status,
                        build: null,
                        failureCode: detail.failure_code,
                        queuePosition: detail.queue_position,
                        canceling: detail.state === "canceling",
                      })
                    : readsData
                      ? "Investigating"
                      : workingText(request, dashboardTitle)}
                </span>
              )}
              {detail !== undefined &&
              (detail.can_cancel ||
                detail.allowed_actions.includes("conclude") ||
                detail.conclude_requested_at !== null) ? (
                <div className="flex items-center gap-2 self-start">
                  {detail.state === "running" ? (
                    <ConcludeButton request={detail} />
                  ) : null}
                  {detail.can_cancel ? (
                    <CancelRequestButton request={detail} />
                  ) : null}
                </div>
              ) : null}
              <QuerySteps
                steps={steps}
                requestId={summary.id}
                range={stepRange}
                latest={4}
              />
              <StepTimeline
                steps={steps}
                working={showsWorkingRow(request, stalled)}
                reconnecting={reconnecting}
                liveText={detail?.live_text}
                requestId={summary.id}
                pane={inPane}
                withMessages={words !== null}
                answer={answerTarget}
              />
              {request.status === "running" ? (
                <RunningFor startedAt={request.started_at} />
              ) : null}
              {stalled ? (
                <Stalled
                  message={query.error?.message ?? ""}
                  retrying={query.isFetching}
                  onRetry={() => void query.refetch()}
                />
              ) : null}
            </div>
          ) : (
            <details
              onToggle={(event) => setDetailsOpen(event.currentTarget.open)}
            >
              <summary className="cursor-pointer text-[13px] text-muted-foreground">
                {detail === undefined
                  ? "Show steps"
                  : stepSummary(
                      detail.steps,
                      tookText(request.started_at, request.finished_at),
                      costText(detail.usage?.cost_usd)
                    )}
              </summary>
              <div className="flex flex-col gap-2.5 pt-2.5 pl-0.5">
                {detail !== undefined ? (
                  <>
                    <QuerySteps
                      steps={steps}
                      requestId={summary.id}
                      range={stepRange}
                    />
                    <StepTimeline
                      steps={steps}
                      working={false}
                      reconnecting={false}
                      requestId={summary.id}
                      pane={inPane}
                      withMessages={words !== null}
                      answer={answerTarget}
                    />
                  </>
                ) : query.isError ? (
                  <div className="flex flex-wrap items-center gap-3 text-[13px] text-muted-foreground">
                    <span>Steps could not be loaded.</span>
                    <RetryButton
                      busy={query.isFetching}
                      onClick={() => void query.refetch()}
                    >
                      Retry
                    </RetryButton>
                  </div>
                ) : (
                  <p className="text-[13px] text-muted-foreground">
                    Loading steps...
                  </p>
                )}
              </div>
            </details>
          )}
          {!active && planChange !== null ? (
            <p className="text-[13px] text-muted-foreground">{planChange}</p>
          ) : null}
          {savedBuild ? (
            <p className="text-[13px]">
              {request.requested_by.id === principal.id
                ? "You"
                : request.requested_by.name}{" "}
              saved what was built as version {request.result_version}.
            </p>
          ) : null}
          {answers && request.status === "succeeded" ? (
            detail?.finding != null ? (
              <RunEvidence requestId={summary.id} finding={detail.finding}>
                <div
                  id={answerElementId}
                  tabIndex={-1}
                  className="flex scroll-mt-4 flex-col gap-3 outline-none"
                >
                  {!investigates ? (
                    <ChatAnswer
                      request={detail}
                      finding={detail.finding}
                      own={request.requested_by.id === principal.id}
                      about={about}
                      onRevised={openNewRun}
                      actions={answerActions}
                    />
                  ) : (
                    <FindingCard
                      finding={detail.finding}
                      showOpenLink
                      chatId={detail.chat_id ?? undefined}
                      actions={answerActions}
                      canSave={request.requested_by.id === principal.id}
                    />
                  )}
                  {detail.finding.ask_on !== null && words !== null ? (
                    <AskOnDashboard
                      askOn={detail.finding.ask_on}
                      prompt={words}
                    />
                  ) : null}
                </div>
              </RunEvidence>
            ) : detail !== undefined &&
              (request.result_kind === "none" || !query.isFetching) ? (
              <p className="text-[13px] text-muted-foreground">
                {noFindingText(detail)}
              </p>
            ) : null
          ) : null}
          {!active &&
          detail !== undefined &&
          detail.versions?.at(-1)?.id === detail.id ? (
            <VersionsStrip request={detail} />
          ) : null}
          {!active && detail !== undefined ? (
            <RerunControl
              request={detail}
              admin={principal.role === "admin"}
              onRerun={(next) => void openNewRun(next)}
            />
          ) : null}
          {editable !== undefined && !editing ? (
            <div className="flex">
              <EditRequestButton
                disabled={editable.disabled}
                onClick={() => setEditing(true)}
              />
            </div>
          ) : null}
          {!answers &&
          (request.status === "succeeded" || savedBuild) &&
          request.result_version !== null &&
          request.dashboard_id !== null ? (
            <ResultCard
              dashboardId={request.dashboard_id}
              version={request.result_version}
              finishedAt={resultFinishedAt(request)}
              eager={loadSteps}
              partial={
                savedBuild && words !== null ? { prompt: words } : undefined
              }
              addMissing={latest}
            />
          ) : null}
          {request.proposal_id != null &&
          (request.status === "succeeded" || live?.settled === "proposed") ? (
            <RunProposal
              proposalId={request.proposal_id}
              dashboardTitle={dashboardTitle}
            />
          ) : null}
          {request.status === "failed" && !savedBuild ? (
            <TurnFailure
              request={request}
              onRetried={onRetried}
              opensRunsIn={opensRunsIn}
            />
          ) : null}
          {request.status === "failed" && !savedBuild && build !== null ? (
            <BuildCard
              request={request}
              build={build}
              mayReadBuild={mayReadBuild}
              onContinued={(next) => void openNewRun(next)}
              compact={buildOnScreen}
            />
          ) : null}
        </div>
      </div>
    </section>
  )
}
