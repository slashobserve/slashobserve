import { useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import {
  ChevronDownIcon,
  ClockIcon,
  CopyIcon,
  EllipsisIcon,
  PencilIcon,
} from "lucide-react"
import { useMemo, useState, type ReactNode } from "react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"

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
import { StatusIcon } from "@/components/status-label"
import {
  buildStatusText,
  planChangeText,
  type BuildProgress,
} from "@/observe/build"
import type { Step } from "@/observe/request-model"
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
  ConcludeButton,
  RerunControl,
  RunStopButton,
} from "@/observe/request-actions"
import { requestOrigin, type OriginFields } from "@/observe/request-origin"
import { runPage, sawWorking } from "@/observe/run-page"
import { runWords } from "@/observe/run-words"
import { useRunPageMove } from "@/observe/use-run-page-move"
import { useSettledRefresh } from "@/observe/use-settled-refresh"

import {
  BudgetTrack,
  LeadingHypothesisBlock,
  RailButtons,
  RunByline,
  RunKindChip,
  RunStateChip,
  RunTitle,
  shownState,
  StageTrack,
} from "@/bench/run-parts"
import {
  CurrentStep,
  problemSteps,
  StepRows,
  StepTicks,
  useElapsed,
  type StepRerun,
} from "@/bench/step-rows"
import { evidenceItems } from "@/bench/claims-model"
import { EditRequestForm, type RequestEdit } from "@/bench/edit-request"
import { RunProposal } from "@/bench/run-proposal"
import {
  useFoldsIntoNewer,
  useVersionsView,
  VersionsStrip,
  VersionTabs,
} from "@/bench/versions-strip"
import {
  evidenceSoFar,
  hypothesisLabel,
  isPartialAnswer,
  leadingHypothesis,
  runKindOf,
  runMetaText,
  runStateOf,
  stepTally,
  windowText,
} from "@/bench/run-record"
import { RunEvidenceContext } from "@/bench/evidence-context"
import { FindingCard } from "@/findings/finding-card"
import { evidencePanels, type Finding } from "@/findings/queries"

import { AskOnDashboard } from "./ask-on-dashboard"
import { ExistingMatches } from "./existing-matches"
import { useAskAdmin } from "./ask-admin"
import { BuildCard } from "./build-card"
import { ResultCard } from "./result-card"
import { RunContext } from "./run-context"
import { useShareFinding } from "./share-finding"
import { StepTimeline, type AnswerTarget } from "./step-timeline"
import {
  RetryButton,
  Stalled,
  TurnFailure,
  useOpenNewRun,
  type RunOpens,
} from "./turn-failure"
import {
  formatRunDuration,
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
  context?: ObserveRequest["context"]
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
  const fromDashboard =
    requestOrigin(summary) === "comment" || summary.panel_id !== null
  if (!fromDashboard) return null
  return (
    <p className="text-xs text-muted-foreground">Sent from the dashboard</p>
  )
}

function ContinuedFrom({ summary }: { summary: TurnSummary }) {
  if (summary.continues_id === null) return null
  return (
    <>
      <p className="text-xs text-muted-foreground">Continues an earlier run</p>
      {summary.continue_note !== null ? (
        <p className="text-xs wrap-anywhere whitespace-pre-wrap text-muted-foreground">
          {summary.continue_note}
        </p>
      ) : null}
    </>
  )
}

function Band({
  children,
  ruled = true,
}: {
  children: ReactNode
  ruled?: boolean
}) {
  return (
    <div
      className={cn("-mx-4 flex flex-col gap-3 px-4", ruled && "border-t pt-3")}
    >
      {children}
    </div>
  )
}

function lastLine(text: string | null | undefined): string | null {
  const line = text
    ?.split("\n")
    .map((item) => item.trim())
    .filter((item) => item !== "")
    .at(-1)
  return line === undefined || line === "" ? null : line
}

function stepEnd(steps: readonly Step[], startedAt: string | null) {
  const last = steps.at(-1)
  if (last === undefined) return startedAt
  const at = Date.parse(last.at)
  return Number.isNaN(at)
    ? startedAt
    : new Date(at + last.duration_ms).toISOString()
}

function RunMenu({
  requestId,
  onEdit,
}: {
  requestId: string
  onEdit: (() => void) | null
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Run actions"
            className="text-muted-foreground hover:text-foreground"
          />
        }
      >
        <EllipsisIcon aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-[200px]">
        {onEdit === null ? null : (
          <DropdownMenuItem onClick={onEdit}>
            <PencilIcon aria-hidden="true" />
            Edit the request
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          onClick={() => {
            navigator.clipboard.writeText(requestId).then(
              () => toast.success("Request ID copied."),
              () =>
                toast.error(
                  "Could not copy. Select the text and press Ctrl+C or Cmd+C."
                )
            )
          }}
        >
          <CopyIcon aria-hidden="true" />
          Copy request ID
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function answerNoteText(pieces: number): string {
  return `The answer is written once the steps finish, so every claim can point at evidence. ${pieces} ${pieces === 1 ? "piece" : "pieces"} so far.`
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
  const narrow = useNarrow()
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
  const own = request.requested_by.id === principal.id
  const shareFinding = useShareFinding(detail, about, own)
  const mayReadBuild = own || live?.read_only === true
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
        own,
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

  const elapsed = useElapsed(active ? request.started_at : null)
  const kind = runKindOf(request)
  const bench =
    kind === "Investigate" ||
    (kind === "Ask" &&
      (active ||
        request.result_kind === "answer" ||
        request.result_kind === "observation"))
  const finding = detail?.finding ?? null
  const state = runStateOf(detail ?? request, kind, finding)
  const partial = request.status === "succeeded" && isPartialAnswer(finding)
  const usage = detail?.usage ?? null
  const tracksStages = readsData && usage?.stage !== undefined
  const editable =
    edit !== undefined && !active && words !== null && own ? edit : undefined
  const stepRange = {
    from: detail?.from ?? null,
    to: detail?.to ?? null,
  }
  const notChecked = finding?.not_checked ?? []
  const askAdmin = useAskAdmin(notChecked)
  const evidenceTitles = useMemo(
    () =>
      new Map(
        finding === null
          ? []
          : evidenceItems(finding).map((item) => [item.id, item.title])
      ),
    [finding]
  )
  const rerun: StepRerun | null =
    !active && detail !== undefined && own
      ? { request: detail, onRerun: (next) => void openNewRun(next) }
      : null
  const meta = runMetaText({
    steps:
      detail === undefined || request.status === "queued"
        ? null
        : detail.steps.length,
    running: request.status === "running",
    took: active
      ? elapsed === null
        ? undefined
        : formatRunDuration(elapsed)
      : tookText(request.started_at, request.finished_at),
    cost: narrow || kind === "Build" ? undefined : costText(usage?.cost_usd),
    window:
      narrow || detail === undefined || kind === "Revise"
        ? null
        : windowText(detail),
  })
  const hypotheses = usage?.hypotheses ?? []
  const tally = stepTally(
    steps,
    request.status === "running",
    hypothesisLabel(hypotheses, usage?.focus)
  )
  const queuedText =
    detail !== undefined &&
    (detail.queue_position !== null || detail.state === "canceling")
      ? buildStatusText({
          status: detail.status,
          build: null,
          failureCode: detail.failure_code,
          queuePosition: detail.queue_position,
          canceling: detail.state === "canceling",
        })
      : null
  const currentText =
    queuedText ??
    lastLine(detail?.live_text) ??
    (readsData ? "Investigating" : "Working")
  const shownProblems =
    !active && request.status === "succeeded" && !detailsOpen
      ? problemSteps(steps, partial)
      : []
  const folded = useFoldsIntoNewer(summary.id, detail?.versions)
  const versions = useVersionsView(
    !active && detail?.versions?.at(-1)?.id === detail?.id
      ? (detail ?? null)
      : null
  )
  const showsAnswer =
    answers &&
    request.status === "succeeded" &&
    (versions === null || versions.view === versions.request.id)
  const answerOffersRerun =
    showsAnswer && detail?.finding != null && !investigates
  const controls =
    detail !== undefined &&
    (detail.can_cancel ||
      detail.allowed_actions.includes("conclude") ||
      detail.conclude_requested_at !== null)
      ? detail
      : null

  if (folded) return null

  return (
    <section
      data-request={summary.id}
      aria-label={`Request ${shortRequestId(summary.id)}`}
      aria-busy={active}
      className={cn(
        "flex scroll-mt-4 flex-col gap-3 rounded-card border px-4 py-3.5",
        active && bench && !narrow && "border-primary"
      )}
    >
      <div className="flex items-start gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <RunKindChip kind={kind} />
          {shownState(kind, state) ? (
            <RunStateChip state={state} proposalId={request.proposal_id} />
          ) : null}
          {versions === null ? null : <VersionTabs versions={versions} />}
        </div>
        <div className="ml-auto flex flex-none items-center gap-1">
          {active && controls !== null ? (
            <>
              {controls.state === "running" ? (
                <ConcludeButton request={controls} />
              ) : null}
              {narrow ? null : <RunStopButton request={controls} />}
            </>
          ) : null}
          {!active && bench && (detail === undefined || steps.length > 0) ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-expanded={detailsOpen}
              onClick={() => setDetailsOpen((open) => !open)}
            >
              <ChevronDownIcon
                aria-hidden="true"
                className={cn(detailsOpen && "rotate-180")}
              />
              Steps
            </Button>
          ) : null}
          {!active && (bench || editable !== undefined) ? (
            <RunMenu
              requestId={summary.id}
              onEdit={
                editable !== undefined &&
                (kind !== "Revise" || request.status !== "succeeded") &&
                !editable.disabled
                  ? () => setEditing(true)
                  : null
              }
            />
          ) : null}
        </div>
      </div>
      <div className="flex flex-col gap-1.5">
        {editing && editable !== undefined && words !== null ? (
          <EditRequestForm
            run={{ kind, dashboardId: request.dashboard_id }}
            prompt={words}
            edit={editable}
            onDone={() => setEditing(false)}
          />
        ) : (
          <RunTitle prompt={words} />
        )}
        <RunContext refs={request.context ?? []} />
        <RunByline
          requester={request.requested_by}
          meta={meta}
          avatar={!narrow}
        />
        <Sender summary={request} />
        <ContinuedFrom summary={request} />
      </div>
      {tracksStages ? (
        <div className="flex flex-col gap-3">
          <StageTrack stage={usage.stage} finished={!active} />
          {active ? (
            <BudgetTrack usage={usage} steps={steps} growth={!narrow} />
          ) : null}
        </div>
      ) : null}
      {active && bench ? (
        <>
          <Band ruled={!narrow}>
            {request.status === "running" ? (
              <StepTicks tally={tally} withText={!narrow} />
            ) : null}
            <CurrentStep
              text={currentText}
              since={
                request.status === "running"
                  ? stepEnd(steps, request.started_at)
                  : null
              }
            />
            {reconnecting ? (
              <p className="text-[13px] text-muted-foreground">
                Reconnecting...
              </p>
            ) : null}
            {stalled ? (
              <Stalled
                message={query.error?.message ?? ""}
                retrying={query.isFetching}
                onRetry={() => void query.refetch()}
              />
            ) : null}
            {narrow ? (
              <RailButtons
                runId={summary.id}
                ledger={
                  readsData && hypotheses.length > 0 ? hypotheses.length : null
                }
                evidence={finding?.evidence.length ?? evidenceSoFar(steps)}
              />
            ) : null}
          </Band>
          {narrow ? null : readsData ? (
            <>
              {leadingHypothesis(usage) === null ? null : (
                <Band>
                  <LeadingHypothesisBlock runId={summary.id} usage={usage} />
                </Band>
              )}
              {steps.length === 0 ? null : (
                <Band>
                  <StepRows
                    steps={steps}
                    requestId={summary.id}
                    range={stepRange}
                    heading="Last steps"
                    latest={4}
                  />
                </Band>
              )}
            </>
          ) : (
            <>
              {steps.length === 0 ? null : (
                <Band>
                  <StepRows
                    steps={steps}
                    requestId={summary.id}
                    range={stepRange}
                  />
                </Band>
              )}
              <Band>
                <p className="flex items-start gap-2 text-[13px] text-muted-foreground">
                  <ClockIcon
                    aria-hidden="true"
                    className="mt-0.5 size-3.5 flex-none"
                  />
                  {answerNoteText(evidenceSoFar(steps))}
                </p>
              </Band>
            </>
          )}
        </>
      ) : null}
      {!active && bench && detailsOpen ? (
        <Band>
          {detail !== undefined ? (
            <StepRows
              steps={steps}
              requestId={summary.id}
              range={stepRange}
              notChecked={notChecked}
              evidenceTitles={evidenceTitles}
              rerun={rerun}
              askAdmin={askAdmin}
            />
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
        </Band>
      ) : null}
      {shownProblems.length > 0 ? (
        <StepRows
          steps={shownProblems}
          requestId={summary.id}
          range={stepRange}
          notChecked={notChecked}
          evidenceTitles={evidenceTitles}
          rerun={rerun}
          askAdmin={askAdmin}
        />
      ) : null}
      {active && !bench ? (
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
              {queuedText ?? workingText(request, dashboardTitle)}
            </span>
          )}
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
          {stalled ? (
            <Stalled
              message={query.error?.message ?? ""}
              retrying={query.isFetching}
              onRetry={() => void query.refetch()}
            />
          ) : null}
        </div>
      ) : null}
      {!active && !bench ? (
        <details onToggle={(event) => setDetailsOpen(event.currentTarget.open)}>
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
              <StepTimeline
                steps={steps}
                working={false}
                reconnecting={false}
                requestId={summary.id}
                pane={inPane}
                withMessages={words !== null}
                answer={answerTarget}
              />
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
      ) : null}
      {!active && planChange !== null ? (
        <p className="text-[13px] text-muted-foreground">{planChange}</p>
      ) : null}
      {savedBuild ? (
        <p className="text-[13px]">
          {own ? "You" : request.requested_by.name} saved what was built as
          version {request.result_version}.
        </p>
      ) : null}
      {showsAnswer ? (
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
                  own={own}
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
                  canSave={own}
                  onShareIntoThread={shareFinding.onShare}
                />
              )}
              {shareFinding.panel}
              {(detail.finding.existing?.length ?? 0) > 0 ? (
                <ExistingMatches
                  matches={detail.finding.existing ?? []}
                  prompt={own && request.dashboard_id === null ? words : null}
                  request={detail}
                />
              ) : null}
              {detail.finding.ask_on !== null && words !== null ? (
                <AskOnDashboard askOn={detail.finding.ask_on} prompt={words} />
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
      {versions === null ? null : <VersionsStrip versions={versions} />}
      {!active && detail !== undefined && !answerOffersRerun ? (
        <RerunControl
          request={detail}
          admin={principal.role === "admin"}
          onRerun={(next) => void openNewRun(next)}
        />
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
          partial={savedBuild && words !== null ? { prompt: words } : undefined}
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
    </section>
  )
}
