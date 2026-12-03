import type { components } from "@/api/schema.gen"
import { describeRange } from "@/lib/time"

type AgentRequest = components["schemas"]["AgentRequest"]
type AgentUsage = components["schemas"]["AgentUsage"]
type AgentStep = components["schemas"]["AgentStep"]
type StepBudget = components["schemas"]["AgentStepBudget"]
type Stage = NonNullable<AgentUsage["stage"]>

export type RunKind = "Ask" | "Investigate" | "Revise" | "Build"

export function runKindOf(
  request: Pick<AgentRequest, "dashboard_id" | "result_kind" | "build"> & {
    kind?: AgentRequest["kind"] | undefined
    proposal_id?: string | null | undefined
  }
): RunKind {
  if (request.kind === "investigate") return "Investigate"
  if (request.result_kind === "answer" || request.result_kind === "observation")
    return "Ask"
  if (request.proposal_id != null || request.result_kind === "proposal")
    return "Revise"
  if (request.dashboard_id !== null) return "Revise"
  if (
    request.build !== null ||
    request.result_kind === "version" ||
    request.result_kind === "partial_version"
  )
    return "Build"
  return "Ask"
}

export type RunStateView = {
  word: string
  tone: "ok" | "warning" | "critical" | "running" | "none"
}

const stageWords: Record<Stage, string> = {
  orient: "Orienting",
  hypothesize: "Hypothesizing",
  test: "Testing",
  conclude: "Concluding",
}

const succeededWords: Record<RunKind, string> = {
  Ask: "Answered",
  Investigate: "Concluded",
  Revise: "Proposed",
  Build: "Saved",
}

export function runStateOf(
  request: Pick<AgentRequest, "status" | "state" | "failure_code"> & {
    queue_position?: number | null | undefined
    usage?: Pick<AgentUsage, "stage"> | null | undefined
  },
  kind: RunKind
): RunStateView {
  if (request.state === "canceling")
    return { word: "Stopping", tone: "running" }
  switch (request.status) {
    case "queued":
      return { word: "Queued", tone: "running" }
    case "running": {
      const stage = request.usage?.stage
      return {
        word:
          kind === "Investigate" && stage !== undefined
            ? stageWords[stage]
            : "Running",
        tone: "running",
      }
    }
    case "succeeded":
      return { word: succeededWords[kind], tone: "ok" }
    case "failed":
      switch (request.failure_code) {
        case "canceled":
          return { word: "Stopped", tone: "none" }
        case "call_ceiling":
        case "model_call_limit":
        case "budget_exhausted":
          return { word: "Stopped at the limit", tone: "warning" }
        case "daily_spend_limit":
          return { word: "Not started", tone: "warning" }
        default:
          return { word: "Run failed", tone: "critical" }
      }
  }
}

export const stages: readonly { id: Stage; label: string }[] = [
  { id: "orient", label: "Orient" },
  { id: "hypothesize", label: "Hypothesize" },
  { id: "test", label: "Test" },
  { id: "conclude", label: "Conclude" },
]

export type StageMark = "done" | "current" | "todo"

export function stageMarks(
  stage: Stage | undefined,
  finished: boolean
): StageMark[] {
  const at = stages.findIndex((item) => item.id === stage)
  return stages.map((_, index) => {
    if (finished && stage === "conclude") return "done"
    if (at < 0) return index === 0 && !finished ? "current" : "todo"
    if (index < at) return "done"
    return index === at ? "current" : "todo"
  })
}

export type Budget = {
  used: number
  limit: number
  ceiling: number | null
  text: string
}

export function budgetOf(
  usage: Pick<AgentUsage, "calls_used" | "call_limit" | "call_ceiling"> | null
): Budget | null {
  if (
    usage === null ||
    usage.calls_used === undefined ||
    usage.call_limit === undefined
  )
    return null
  const ceiling = usage.call_ceiling ?? null
  const calls = `${usage.calls_used} of ${usage.call_limit} calls`
  return {
    used: usage.calls_used,
    limit: usage.call_limit,
    ceiling,
    text: ceiling === null ? calls : `${calls}, ceiling ${ceiling}`,
  }
}

export function budgetStepText(budget: StepBudget): string {
  const because =
    budget.hypotheses === undefined || budget.hypotheses.length === 0
      ? ""
      : ` after ${budget.hypotheses.map((id) => id.toUpperCase()).join(" and ")} moved forward`
  return `Budget raised from ${budget.from} to ${budget.to} calls${because}. It stops at the ceiling of ${budget.ceiling}.`
}

export function lastBudgetStep(steps: readonly AgentStep[]): StepBudget | null {
  for (let index = steps.length - 1; index >= 0; index -= 1) {
    const budget = steps[index]?.budget
    if (budget !== undefined) return budget
  }
  return null
}

export function windowText(
  request: Pick<AgentRequest, "from" | "to" | "as_of"> & {
    scope?: Pick<components["schemas"]["Scope"], "time_zone"> | null
  }
): string | null {
  if (request.from === null || request.to === null) return null
  const zone = request.scope?.time_zone ?? undefined
  const range = describeRange(request.from, request.to, [], zone)
  return request.as_of === null ? range : `${range}, replayed`
}

export function runMetaText(parts: {
  steps: number
  running: boolean
  took?: string | undefined
  cost?: string | undefined
  window?: string | null | undefined
}): string {
  const items = [
    parts.running
      ? `step ${parts.steps}`
      : `${parts.steps} ${parts.steps === 1 ? "step" : "steps"}`,
    parts.took,
    parts.cost === undefined
      ? undefined
      : parts.running
        ? `${parts.cost} so far`
        : parts.cost,
    parts.window ?? undefined,
  ]
  return items.filter((item) => item !== undefined).join(" · ")
}

export function evidenceLabel(evidenceId: string): string {
  const number = /^evidence-([0-9]+)$/.exec(evidenceId)?.[1]
  return number === undefined ? evidenceId : `E${number}`
}

export function queryResultText(
  query: Pick<
    components["schemas"]["AgentStepQuery"],
    "rows" | "series" | "points" | "empty"
  >
): string {
  if (query.empty) return "no data"
  if (query.rows > 0)
    return `${query.rows} ${query.rows === 1 ? "row" : "rows"}`
  if (query.series > 0) {
    return `${query.series} series, ${query.points} ${query.points === 1 ? "point" : "points"}`
  }
  return `${query.points} ${query.points === 1 ? "point" : "points"}`
}

export function durationText(ms: number): string {
  if (ms < 1000) return `${Math.max(0, Math.round(ms))}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

export function evidenceElementId(requestId: string, evidenceId: string) {
  return `run-${requestId}-${evidenceId}`
}

export function hypothesisWord(
  hypothesis: { id: string; status: "open" | "supported" | "ruled_out" },
  focus: string | undefined,
  finished: boolean
): string {
  switch (hypothesis.status) {
    case "open":
      return hypothesis.id === focus ? "Testing" : "Open"
    case "supported":
      return finished ? "Confirmed" : "Supported"
    case "ruled_out":
      return "Ruled out"
  }
}
