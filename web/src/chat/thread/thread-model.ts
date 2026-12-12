import type { ObserveRequest } from "@/observe/queries"

import { isWorking, type ChatMessage } from "../chat-messages"
import {
  clockTime,
  digestMood,
  digestTitle,
  durationText,
  outcomeWord,
  runKindWord,
  stepLine,
} from "../message-model"

export const queuedLineText = "Queued: starts when this step ends"

export type ThreadTab = "thread" | "steps" | "evidence"

export function threadWorking(
  request: Pick<ObserveRequest, "state"> | undefined
): boolean {
  return request !== undefined && isWorking(request.state)
}

export function runAtText(
  root: ChatMessage,
  request: ObserveRequest | undefined
): string {
  return `Run at ${clockTime(request?.started_at ?? root.created_at)}`
}

export function threadStatusLine(
  root: ChatMessage,
  request: ObserveRequest | undefined
): string {
  const digest = root.thread?.digest
  const kind = runKindWord(root.run?.kind ?? request?.kind)
  const progress =
    request !== undefined && threadWorking(request)
      ? stepLine(request.steps.length, request.usage?.call_limit)
      : digestMood(digest) === "working"
        ? null
        : outcomeWord(digest)
  return [runAtText(root, request), kind, progress]
    .filter((part) => part !== null)
    .join(" · ")
}

export type QueuedFollowUp = { prompt: string; at: string }

export function queuedFollowUpFor(
  followUp: QueuedFollowUp | null | undefined,
  request: ObserveRequest | undefined
): QueuedFollowUp | null {
  if (followUp === null || followUp === undefined) return null
  if (!threadWorking(request)) return null
  const startedAt = request?.started_at
  if (startedAt === null || startedAt === undefined) return followUp
  return Date.parse(followUp.at) >= Date.parse(startedAt) ? followUp : null
}

export function replyRunStatus(reply: {
  run?: { status: string } | null
}): "queued" | "running" | null {
  const status = reply.run?.status
  return status === "queued" || status === "running" ? status : null
}

export function threadTitle(root: ChatMessage): string {
  return digestTitle(root)
}

function costText(request: ObserveRequest): string | null {
  const cost = request.usage?.cost_usd
  return cost === null || cost === undefined ? null : `$${cost.toFixed(2)}`
}

function modelText(request: ObserveRequest): string | null {
  if (request.model === undefined || request.model === null) return null
  return request.effort === undefined || request.effort === null
    ? request.model
    : `${request.model}, ${request.effort}`
}

export function runCardMeta(request: ObserveRequest): string {
  const steps = request.steps.length
  return [
    `${steps} ${steps === 1 ? "step" : "steps"}`,
    durationText(request.started_at, request.finished_at),
    costText(request),
    modelText(request),
  ]
    .filter((part) => part !== null)
    .join(" · ")
}

export function runLineText(request: ObserveRequest): string {
  return [
    runKindWord(request.kind),
    modelText(request),
    durationText(request.started_at, request.finished_at),
    costText(request),
  ]
    .filter((part) => part !== null)
    .join(" · ")
}

type ThreadActions = {
  stop: boolean
  resolve: boolean
  reopen: boolean
  rerun: boolean
}

export function threadActions(
  root: ChatMessage,
  request: ObserveRequest | undefined
): ThreadActions {
  const working = threadWorking(request)
  const resolved = root.thread?.resolved_at != null
  return {
    stop: working && request?.can_cancel === true,
    resolve: !working && !resolved,
    reopen: !working && resolved,
    rerun: !working && request?.allowed_actions.includes("rerun") === true,
  }
}

export function tabCounts(
  replies: number,
  request: ObserveRequest | undefined
): Record<ThreadTab, number> {
  return {
    thread: replies,
    steps: 0,
    evidence: request?.finding?.evidence.length ?? 0,
  }
}
