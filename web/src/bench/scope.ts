import type { components } from "@/api/schema.gen"
import {
  browserZoneName,
  describeRange,
  isTimeValue,
  readTimeInput,
} from "@/lib/time"

type Scope = components["schemas"]["Scope"]
type ScopeInput = components["schemas"]["ScopeInput"]
type DatasourceStatus = components["schemas"]["DatasourceStatus"]

export type ScopeDraft = {
  from: string
  to: string
  timeZone: string
  asOf: string | null
  datasourceUids: string[]
  services: string[]
}

const defaultWindow = { from: "now-1h", to: "now" } as const

export function draftOf(
  scope: Scope | null | undefined,
  browserZone: string
): ScopeDraft {
  if (scope == null) {
    return {
      ...defaultWindow,
      timeZone: browserZone,
      asOf: null,
      datasourceUids: [],
      services: [],
    }
  }
  return {
    from: scope.from ?? defaultWindow.from,
    to: scope.to ?? defaultWindow.to,
    timeZone: scope.time_zone ?? "UTC",
    asOf: scope.as_of,
    datasourceUids: scope.datasource_uids,
    services: scope.services,
  }
}

export function scopeInputOf(draft: ScopeDraft): ScopeInput {
  return {
    from: draft.from,
    to: draft.to,
    time_zone: draft.timeZone,
    ...(draft.asOf === null ? {} : { as_of: draft.asOf }),
    ...(draft.datasourceUids.length === 0
      ? {}
      : { datasource_uids: draft.datasourceUids }),
    ...(draft.services.length === 0 ? {} : { services: draft.services }),
  }
}

const relativeWindow = /^now-([1-9][0-9]*[mhd])$/

export function signalWindowOf(
  draft: Pick<ScopeDraft, "from" | "to">
): string | undefined {
  if (draft.to !== "now") return undefined
  return relativeWindow.exec(draft.from)?.[1]
}

export function windowText(
  draft: Pick<ScopeDraft, "from" | "to" | "timeZone">
): string {
  return describeRange(draft.from, draft.to, undefined, draft.timeZone)
}

export type Health = {
  word: string
  tone: "ok" | "warning" | "critical" | "none"
}

export function healthOf(
  datasource: Pick<DatasourceStatus, "health_state" | "slow" | "failure_kind">
): Health {
  const state = datasource.health_state
  if (state === "healthy") {
    return datasource.slow === true
      ? { word: "slow", tone: "warning" }
      : { word: "healthy", tone: "ok" }
  }
  if (state === "failing" || state === "rechecking") {
    return datasource.failure_kind === "transient"
      ? { word: "unreachable", tone: "critical" }
      : { word: "failing", tone: "critical" }
  }
  return { word: "unchecked", tone: "none" }
}

export function datasourcesInScope<T extends { uid: string }>(
  draft: Pick<ScopeDraft, "datasourceUids">,
  all: readonly T[]
): T[] {
  if (draft.datasourceUids.length === 0) return [...all]
  return all.filter((datasource) =>
    draft.datasourceUids.includes(datasource.uid)
  )
}

export function healthyCountText(
  inScope: readonly Pick<DatasourceStatus, "health_state" | "slow">[]
): string {
  const healthy = inScope.filter(
    (datasource) =>
      datasource.health_state === "healthy" && datasource.slow !== true
  ).length
  return `${healthy} of ${inScope.length} healthy`
}

export function servicesText(services: readonly string[]): string {
  const [first, second] = services
  if (first === undefined) return "All services"
  if (second === undefined) return first
  if (services.length === 2) return `${first}, ${second}`
  return `${first} +${services.length - 1}`
}

export function datasourcesText(count: number, total: number): string {
  if (count === total) {
    return count === 1 ? "1 datasource" : `${count} datasources`
  }
  return `${count} of ${total} datasources`
}

function instantOf(value: string): Date {
  return /^[0-9]+$/.test(value) ? new Date(Number(value)) : new Date(value)
}

export function asOfText(asOf: string, zone: string): string {
  const at = instantOf(asOf)
  if (Number.isNaN(at.getTime())) return asOf
  const parts = new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(at)
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((item) => item.type === type)?.value ?? ""
  return `${part("day")} ${part("month")} ${part("hour")}:${part("minute")} ${browserZoneName(at, zone)}`
}

export function scopeLine(
  draft: ScopeDraft,
  inScope: number,
  total: number
): string {
  return [
    draft.asOf === null
      ? windowText(draft)
      : `As of ${asOfText(draft.asOf, draft.timeZone)}`,
    datasourcesText(inScope, total),
    servicesText(draft.services),
  ].join(" · ")
}

export function readAsOf(
  input: string,
  zone: string,
  now: number = Date.now()
): { value: string } | { problem: string } {
  const text = input.trim()
  if (text === "" || (isTimeValue(text) && text.startsWith("now"))) {
    return { problem: "Enter a date and time, like 2026-11-14 09:00." }
  }
  const read = readTimeInput(text, zone)
  if (read.value === undefined) return { problem: read.problem }
  const ms = instantOf(read.value).getTime()
  if (!(ms < now)) return { problem: "Pick a time in the past." }
  return { value: String(ms) }
}

export function toggled(list: readonly string[], item: string): string[] {
  return list.includes(item)
    ? list.filter((existing) => existing !== item)
    : [...list, item]
}

export function turnScopeOf(draft: ScopeDraft): {
  from: string
  to: string
  timeZone: string
  asOf?: string
  datasourceUids: string[]
  services: string[]
} {
  return {
    from: draft.from,
    to: draft.to,
    timeZone: draft.timeZone,
    ...(draft.asOf === null ? {} : { asOf: draft.asOf }),
    datasourceUids: draft.datasourceUids,
    services: draft.services,
  }
}
