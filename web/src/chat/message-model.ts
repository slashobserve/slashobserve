import type { components } from "@/api/schema.gen"
import { formatRunDuration, turnDurationMs } from "@/chat/turn-model"
import { formatShortRelative } from "@/lib/time"

import type { ChatMessage } from "./chat-messages"

type ContextRef = components["schemas"]["ContextRef"]
type Digest = components["schemas"]["ThreadDigest"]

const runKindWords: Record<string, string> = {
  investigate: "Investigation",
  revise: "Revise",
  ask: "Ask",
  build: "Build",
}

export function runKindWord(kind: string | undefined): string | null {
  if (kind === undefined) return null
  return runKindWords[kind] ?? null
}

export type DigestMood = "working" | "done" | "proposal" | "failed" | "idle"

export function digestMood(digest: Digest | null | undefined): DigestMood {
  const run = digest?.run
  if (run === undefined)
    return digest?.proposal === undefined ? "idle" : "proposal"
  switch (run.state) {
    case "queued":
    case "running":
    case "canceling":
    case "input_required":
      return "working"
    case "failed":
    case "canceled":
      return "failed"
    default:
      return run.result_kind === "proposal" || digest?.proposal !== undefined
        ? "proposal"
        : "done"
  }
}

export function outcomeWord(digest: Digest | null | undefined): string | null {
  const run = digest?.run
  if (run === undefined) return null
  switch (run.state) {
    case "failed":
      return "Failed"
    case "canceled":
      return "Stopped"
    case "succeeded":
      break
    default:
      return null
  }
  switch (run.result_kind) {
    case "answer":
    case "observation":
      return "Finding"
    case "proposal":
      return "Proposal ready"
    case "version":
    case "partial_version":
      return "Saved"
    case "suggestion":
      return "Suggestion"
    default:
      return "Done"
  }
}

export function stepLine(steps: number, limit: number | undefined): string {
  return limit === undefined
    ? `step ${steps}`
    : `step ${steps} of about ${limit}`
}

export function startedText(
  startedAt: string | null,
  now: number
): string | null {
  if (startedAt === null) return null
  const when = formatShortRelative(startedAt, now)
  return when === "Just now" ? "Started just now" : `Started ${when}`
}

export function durationText(
  startedAt: string | null,
  finishedAt: string | null
): string | null {
  if (finishedAt === null) return null
  const ms = turnDurationMs(startedAt, finishedAt, 0)
  if (ms === null) return null
  const seconds = Math.round(ms / 1000)
  if (seconds < 60) return `${seconds} s`
  if (seconds < 3600) {
    const minutes = Math.floor(seconds / 60)
    const rest = seconds % 60
    return rest === 0 ? `${minutes} min` : `${minutes} min ${rest} s`
  }
  return formatRunDuration(ms)
}

export function repliesText(
  replies: number,
  lastReplyAt: string | null,
  now: number
): string {
  if (replies === 0) return "no replies"
  const noun = replies === 1 ? "reply" : "replies"
  return lastReplyAt === null
    ? `${replies} ${noun}`
    : `${replies} ${noun} · last ${formatShortRelative(lastReplyAt, now).toLowerCase()}`
}

export function digestTitle(message: ChatMessage): string {
  const digest = message.thread?.digest
  return (
    digest?.answer?.title ||
    digest?.proposal?.title ||
    digest?.root ||
    message.body
  )
}

type BodyPart =
  | { kind: "text"; text: string }
  | { kind: "ref"; ref: ContextRef; text: string }

function named(ref: ContextRef): boolean {
  return ref.kind !== "time_range" && ref.name !== ""
}

export function bodyParts(
  body: string,
  context: readonly ContextRef[]
): { parts: BodyPart[]; unplaced: ContextRef[] } {
  const found: { at: number; ref: ContextRef }[] = []
  const unplaced: ContextRef[] = []
  const taken: [number, number][] = []
  const longestFirst = [...context].sort(
    (a, b) => b.name.length - a.name.length
  )
  for (const ref of longestFirst) {
    if (!named(ref)) {
      unplaced.push(ref)
      continue
    }
    const at = body.indexOf(ref.name)
    const end = at + ref.name.length
    if (at < 0 || taken.some(([from, to]) => at < to && end > from)) {
      unplaced.push(ref)
      continue
    }
    taken.push([at, end])
    found.push({ at, ref })
  }
  found.sort((a, b) => a.at - b.at)
  const parts: BodyPart[] = []
  let cursor = 0
  for (const { at, ref } of found) {
    if (at > cursor) parts.push({ kind: "text", text: body.slice(cursor, at) })
    parts.push({ kind: "ref", ref, text: ref.name })
    cursor = at + ref.name.length
  }
  if (cursor < body.length) {
    parts.push({ kind: "text", text: body.slice(cursor) })
  }
  return { parts, unplaced }
}

type MessageKind = "answer" | "message"

export function messageKind(message: ChatMessage): MessageKind {
  return message.kind === "run" && message.run !== null ? "answer" : "message"
}

const clock = new Intl.DateTimeFormat("en-GB", {
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
})

export function clockTime(iso: string): string {
  const at = new Date(iso)
  return Number.isNaN(at.getTime()) ? "" : clock.format(at)
}
