import type { StatusTone } from "@/components/status-label"
import { eventTypeSummary } from "@/settings/webhooks/event-types"

import type { SavedAgentTrigger } from "./triggers"

type Kind = SavedAgentTrigger["kind"]
type RuleFilter = NonNullable<SavedAgentTrigger["rule"]>
type RuleState = NonNullable<SavedAgentTrigger["rule_status"]>["state"]

export const kindText: Record<Kind, string> = {
  event: "Event",
  rule: "Rule",
  schedule: "Schedule",
}

export const signalText: Record<RuleFilter["signal"], string> = {
  error_rate: "Error rate",
  p95_latency_ms: "p95 latency",
  request_rate: "Request rate",
}

export const signalUnit: Record<RuleFilter["signal"], string> = {
  error_rate: "%",
  p95_latency_ms: " ms",
  request_rate: " requests a second",
}

export const ruleStateText: Record<RuleState, string> = {
  ok: "OK",
  pending: "Pending",
  firing: "Firing",
  no_data: "No data",
  error: "Cannot read",
}

export const ruleStateTone: Record<RuleState, StatusTone> = {
  ok: "ok",
  pending: "warning",
  firing: "critical",
  no_data: "none",
  error: "warning",
}

function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? "" : "s"}`
}

export function durationText(seconds: number): string {
  if (seconds >= 86400 && seconds % 86400 === 0) {
    return plural(seconds / 86400, "day")
  }
  if (seconds >= 3600 && seconds % 3600 === 0) {
    return plural(seconds / 3600, "hour")
  }
  if (seconds >= 60 && seconds % 60 === 0) {
    return plural(seconds / 60, "minute")
  }
  return plural(seconds, "second")
}

function ruleSentence(rule: RuleFilter): string {
  const hold =
    rule.hold_seconds === undefined || rule.hold_seconds === 0
      ? ""
      : ` for ${durationText(rule.hold_seconds)}`
  return `${signalText[rule.signal]} of ${rule.service} ${rule.comparison} ${rule.threshold}${signalUnit[rule.signal]}${hold}`
}

function scopeText(
  event: NonNullable<SavedAgentTrigger["event"]>,
  folderTitle: (id: string) => string
): string {
  if (typeof event.dashboard_id === "string") return " on one dashboard"
  if (typeof event.observation_id === "string") return " on one observation"
  if (typeof event.folder_id === "string")
    return ` in ${folderTitle(event.folder_id)}`
  return ""
}

export function triggerSentence(
  trigger: SavedAgentTrigger,
  folderTitle: (id: string) => string
): string {
  if (trigger.kind === "rule" && trigger.rule !== null) {
    return ruleSentence(trigger.rule)
  }
  if (trigger.kind === "schedule" && trigger.schedule !== null) {
    return `Every ${durationText(trigger.schedule.interval_seconds).replace(/^1 /, "")}`
  }
  if (trigger.event !== null) {
    return `${eventTypeSummary(trigger.event.types)}${scopeText(trigger.event, folderTitle)}`
  }
  return kindText[trigger.kind]
}

export function cooldownText(seconds: number): string {
  return seconds === 0
    ? "Wakes every time it matches."
    : `Quiet for ${durationText(seconds)} after each wake.`
}
