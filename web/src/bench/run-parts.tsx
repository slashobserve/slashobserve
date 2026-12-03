import { Link } from "@tanstack/react-router"
import { CompassIcon } from "lucide-react"

import type { components } from "@/api/schema.gen"
import { CopyButton } from "@/components/copy-button"
import { buttonVariants } from "@/components/ui/button"
import { datasourceTypeOf, useDatasources } from "@/datasources/queries"

import { useRailRoute } from "./evidence-context"
import { StatusIcon, StatusLabel } from "@/components/status-label"
import { stepRefusalText } from "@/chat/failure-text"
import { tookText } from "@/chat/turn-model"
import { costText } from "@/observe/conversation"
import { cn } from "@/lib/utils"

import {
  budgetOf,
  budgetStepText,
  durationText,
  evidenceElementId,
  evidenceLabel,
  hypothesisWord,
  lastBudgetStep,
  queryResultText,
  runKindOf,
  runMetaText,
  runStateOf,
  stageMarks,
  stages,
  windowText,
  type RunKind,
} from "./run-record"
import { stepExploreTarget, type StepRange } from "./step-explore"

type AgentStep = components["schemas"]["AgentStep"]
type AgentUsage = components["schemas"]["AgentUsage"]
type AgentRequest = components["schemas"]["AgentRequest"]

type HeaderRun = Parameters<typeof runKindOf>[0] &
  Parameters<typeof runStateOf>[0] &
  Pick<AgentRequest, "started_at" | "finished_at">

function RunKindChip({ kind }: { kind: RunKind }) {
  return (
    <span className="rounded-chip border px-1.5 py-px text-xs font-medium">
      {kind}
    </span>
  )
}

export function RunHeaderLine({
  run,
  detail,
}: {
  run: HeaderRun
  detail: AgentRequest | undefined
}) {
  const kind = runKindOf(run)
  const state = runStateOf(detail ?? run, kind)
  const active = run.status === "queued" || run.status === "running"
  const meta =
    detail === undefined
      ? null
      : runMetaText({
          steps: detail.steps.length,
          running: active,
          took: tookText(run.started_at, run.finished_at),
          cost: costText(detail.usage?.cost_usd),
          window: windowText(detail),
        })
  return (
    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[13px]">
      <RunKindChip kind={kind} />
      <StatusLabel tone={state.tone}>{state.word}</StatusLabel>
      {meta === null ? null : (
        <span className="ml-auto text-xs text-muted-foreground">{meta}</span>
      )}
    </div>
  )
}

export function StageTrack({
  stage,
  finished,
}: {
  stage: AgentUsage["stage"]
  finished: boolean
}) {
  const marks = stageMarks(stage, finished)
  return (
    <ol
      aria-label="Investigation stages"
      className="grid grid-cols-4 gap-1 text-xs"
    >
      {stages.map((item, index) => {
        const mark = marks[index] ?? "todo"
        return (
          <li
            key={item.id}
            aria-current={mark === "current" ? "step" : undefined}
            className="flex flex-col gap-1"
          >
            <span
              aria-hidden="true"
              className={cn(
                "h-1 rounded-full",
                mark === "todo" ? "bg-muted" : "bg-foreground",
                mark === "current" && "bg-foreground/60"
              )}
            />
            <span
              className={cn(
                mark === "todo" ? "text-muted-foreground" : "text-foreground",
                mark === "current" && "font-medium"
              )}
            >
              {item.label}
              {mark === "done" ? <span className="sr-only">, done</span> : null}
              {mark === "current" ? (
                <span className="sr-only">, current</span>
              ) : null}
            </span>
          </li>
        )
      })}
    </ol>
  )
}

export function BudgetTrack({
  usage,
  steps,
}: {
  usage: AgentUsage | null
  steps: readonly AgentStep[]
}) {
  const budget = budgetOf(usage)
  if (budget === null) return null
  const scale = Math.max(budget.ceiling ?? budget.limit, budget.limit, 1)
  const growth = lastBudgetStep(steps)
  return (
    <div className="flex flex-col gap-1 text-xs">
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-medium">Budget</span>
        <span className="text-muted-foreground">{budget.text}</span>
      </div>
      <div
        role="meter"
        aria-label="Model calls used"
        aria-valuemin={0}
        aria-valuemax={budget.limit}
        aria-valuenow={Math.min(budget.used, budget.limit)}
        aria-valuetext={budget.text}
        className="relative h-1.5 overflow-hidden rounded-full bg-muted"
      >
        <span
          className="absolute inset-y-0 left-0 bg-border"
          style={{ width: `${(budget.limit / scale) * 100}%` }}
        />
        <span
          className="absolute inset-y-0 left-0 bg-foreground"
          style={{
            width: `${(Math.min(budget.used, budget.limit) / scale) * 100}%`,
          }}
        />
      </div>
      {growth === null ? null : (
        <p className="text-muted-foreground">{budgetStepText(growth)}</p>
      )}
    </div>
  )
}

export function Ledger({
  usage,
  finished,
}: {
  usage: AgentUsage | null
  finished: boolean
}) {
  const hypotheses = usage?.hypotheses ?? []
  if (hypotheses.length === 0) return null
  return (
    <details className="text-[13px]" open={!finished}>
      <summary className="cursor-pointer text-muted-foreground">
        Hypotheses ({hypotheses.length})
      </summary>
      <p className="pt-1.5 text-xs text-muted-foreground">
        Ruled-out rows stay: what it is not is part of the answer. Only you and
        Admins see this ledger.
      </p>
      <ol aria-label="Hypothesis ledger" className="flex flex-col gap-2 pt-2">
        {hypotheses.map((hypothesis, index) => {
          const word = hypothesisWord(hypothesis, usage?.focus, finished)
          return (
            <li key={hypothesis.id} className="flex flex-col gap-0.5">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-mono text-xs">H{index + 1}</span>
                <StatusLabel
                  tone={
                    hypothesis.status === "supported"
                      ? "ok"
                      : word === "Testing"
                        ? "warning"
                        : "none"
                  }
                >
                  <span className="text-xs">{word}</span>
                </StatusLabel>
                <span
                  className={cn(
                    "min-w-0 wrap-anywhere",
                    hypothesis.status === "ruled_out" && "text-muted-foreground"
                  )}
                >
                  {hypothesis.text}
                </span>
              </span>
              {hypothesis.evidence?.map((line, lineIndex) => (
                <span
                  key={lineIndex}
                  className="pl-6 text-xs wrap-anywhere text-muted-foreground"
                >
                  {line}
                </span>
              ))}
              {hypothesis.status === "open" && hypothesis.next !== undefined ? (
                <span className="pl-6 text-xs wrap-anywhere text-muted-foreground">
                  Next: {hypothesis.next}
                </span>
              ) : null}
            </li>
          )
        })}
      </ol>
    </details>
  )
}

function showEvidence(elementId: string) {
  const element = document.getElementById(elementId)
  if (element === null) return
  element.scrollIntoView({ block: "nearest" })
  element.focus({ preventScroll: true })
}

function QueryStep({
  step,
  requestId,
  range,
  datasourceType,
}: {
  step: AgentStep
  requestId: string
  range: StepRange
  datasourceType: (uid: string) => string | undefined
}) {
  const rail = useRailRoute()
  const query = step.query
  const explore =
    query === undefined
      ? null
      : stepExploreTarget(
          query,
          step.tool,
          datasourceType(query.datasource_uid),
          range
        )
  const failed = step.status === "error"
  const refusal = failed ? stepRefusalText(step.message) : null
  return (
    <li className="flex items-start gap-2 text-[13px]">
      <span className="flex h-[1.45em] items-center">
        <StatusIcon tone={failed ? "critical" : "ok"} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
          <span className="min-w-0 wrap-anywhere">
            {query === undefined
              ? step.tool
              : `${step.tool} · ${query.datasource_name}`}
          </span>
          <span className="text-xs text-muted-foreground">
            {durationText(step.duration_ms)}
          </span>
          {failed ? <span className="sr-only">failed</span> : null}
        </span>
        {query === undefined ? null : (
          <span className="group/query flex min-w-0 items-start gap-1">
            <code className="line-clamp-3 min-w-0 flex-1 rounded-control bg-muted px-2 py-1 font-mono text-xs wrap-anywhere whitespace-pre-wrap">
              {query.text}
            </code>
            <CopyButton
              text={query.text}
              label="Copy query"
              variant="ghost"
              size="icon-xs"
            />
            {explore === null ? null : (
              <Link
                {...explore}
                aria-label="Open in Explore"
                title="Open in Explore"
                className={cn(
                  buttonVariants({ variant: "ghost", size: "icon-xs" }),
                  "text-muted-foreground"
                )}
              >
                <CompassIcon aria-hidden="true" />
              </Link>
            )}
          </span>
        )}
        {query === undefined || failed ? null : (
          <span className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted-foreground">
            <span>{queryResultText(query)}</span>
            {query.evidence_id === undefined ? null : (
              <button
                type="button"
                onClick={() => {
                  const evidenceId = query.evidence_id ?? ""
                  if (rail === null) {
                    showEvidence(evidenceElementId(requestId, evidenceId))
                  } else {
                    rail.pick(requestId, evidenceId)
                  }
                }}
                className="rounded-sm text-foreground underline outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                became {evidenceLabel(query.evidence_id)}
              </button>
            )}
          </span>
        )}
        {failed ? (
          <span className="text-xs wrap-anywhere">
            {refusal ?? step.message}
          </span>
        ) : null}
      </span>
    </li>
  )
}

function shownSteps(steps: readonly AgentStep[]): AgentStep[] {
  return steps.filter(
    (step) =>
      step.query !== undefined ||
      (step.status === "error" &&
        (step.phase === "query" || stepRefusalText(step.message) !== null))
  )
}

export function QuerySteps({
  steps,
  requestId,
  range,
  latest,
}: {
  steps: readonly AgentStep[]
  requestId: string
  range: StepRange
  latest?: number | undefined
}) {
  const datasources = useDatasources().data
  const reads = shownSteps(steps)
  if (reads.length === 0) return null
  const shown = latest === undefined ? reads : reads.slice(-latest)
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs text-muted-foreground">
        {latest !== undefined && reads.length > shown.length
          ? `Last ${shown.length} of ${reads.length} queries`
          : `${reads.length} ${reads.length === 1 ? "query" : "queries"}`}
      </p>
      <ul aria-label="Queries" className="flex flex-col gap-2">
        {shown.map((step, index) => (
          <QueryStep
            key={`${step.at}-${index}`}
            step={step}
            requestId={requestId}
            range={range}
            datasourceType={(uid) => datasourceTypeOf(datasources, uid)}
          />
        ))}
      </ul>
    </div>
  )
}
