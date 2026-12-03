import { requestOrigin, type OriginFields } from "@/observe/request-origin"

import type { RunKind } from "./composer-kind"

export const queueHint =
  "Run in progress. You can queue a follow-up; it starts when this run ends."
export const replaceHint =
  "Run in progress. Sending replaces the queued follow-up."

export function runHint(active: boolean, queued: boolean): string | null {
  if (!active) return null
  return queued ? replaceHint : queueHint
}

type LatestTurn = OriginFields & {
  status: "queued" | "running" | "succeeded" | "failed"
}

function isActive(turn: LatestTurn): boolean {
  return turn.status === "queued" || turn.status === "running"
}

export function defaultKindAfter(
  latest: LatestTurn | undefined,
  replaying: boolean
): RunKind {
  if (latest === undefined) return "ask"
  if (latest.kind === "investigate") {
    return isActive(latest) || replaying ? "investigate" : "ask"
  }
  return requestOrigin(latest) === "prompt" ? "revise" : "ask"
}

export function followUpPlaceholder(input: {
  active: boolean
  kind: RunKind | null
  about: "dashboard" | "observation" | null
  dashboardTitle: string | undefined
  replaying: boolean
  afterFinding: boolean
  scoped: boolean
  narrow: boolean
  queued: boolean
}): string {
  const dashboard = input.dashboardTitle ?? "this dashboard"
  if (input.active) {
    if (!input.queued) return "Queue a follow-up"
    return input.narrow
      ? "Replace the queued one"
      : "Replace the queued follow-up"
  }
  if (input.kind === "revise") return `Describe another change to ${dashboard}`
  if (input.kind === "investigate") {
    if (input.replaying) return "Investigate inside the replay window"
    return input.about === "dashboard"
      ? `Investigate something on ${dashboard}`
      : "Describe what to investigate"
  }
  if (input.afterFinding) return "Ask about this finding"
  if (input.about === "dashboard") return `Ask about ${dashboard}`
  if (input.about === "observation") return "Ask about this observation"
  if (input.replaying) return "Ask inside the replay window"
  if (!input.scoped) return "Ask a follow-up, or describe a dashboard to build"
  return input.narrow
    ? "Ask a follow-up"
    : "Ask a follow-up about the same scope"
}
