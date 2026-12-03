import type { SignalParams } from "@/api/keys"
import type { components } from "@/api/schema.gen"

import { asOfText, signalWindowOf, windowText, type ScopeDraft } from "./scope"

type SignalMove = components["schemas"]["SignalMove"]
type Suggested =
  components["schemas"]["SuggestedQuestions"]["suggestions"][number]

const minutesPer = { m: 1, h: 60, d: 1440 } as const
const shortestMinutes = 5
const longestMinutes = 1440

type SignalRead = { params: SignalParams; asOf: string | null }

function signalWindow(
  draft: Pick<ScopeDraft, "from" | "to" | "asOf">,
  admin: boolean
): string | null {
  if (draft.asOf !== null && !admin) return null
  const window = signalWindowOf(draft)
  if (window === undefined) return null
  const unit = window.slice(-1)
  if (unit !== "m" && unit !== "h" && unit !== "d") return null
  const minutes = Number(window.slice(0, -1)) * minutesPer[unit]
  return minutes >= shortestMinutes && minutes <= longestMinutes ? window : null
}

export function signalReadOf(
  draft: ScopeDraft,
  admin: boolean
): SignalRead | null {
  const window = signalWindow(draft, admin)
  if (window === null) return null
  return {
    params: {
      window,
      services: draft.services,
      datasources: draft.datasourceUids,
      tz: draft.timeZone,
    },
    asOf: draft.asOf,
  }
}

export function signalQueryOf(params: SignalParams, asOf: string) {
  return {
    ...(params.window === undefined ? {} : { window: params.window }),
    ...(params.services === undefined || params.services.length === 0
      ? {}
      : { service: params.services }),
    ...(params.datasources === undefined || params.datasources.length === 0
      ? {}
      : { datasource: params.datasources }),
    as_of: asOf,
  }
}

export function suggestedCaption(
  draft: Pick<ScopeDraft, "asOf" | "timeZone">
): string | null {
  return draft.asOf === null
    ? null
    : `Suggested as of ${asOfText(draft.asOf, draft.timeZone)}`
}

export function changedHeading(
  draft: Pick<ScopeDraft, "from" | "to" | "timeZone" | "asOf">
): string {
  const asOf =
    draft.asOf === null ? "" : ` as of ${asOfText(draft.asOf, draft.timeZone)}`
  return `What changed · ${windowText(draft)}${asOf} against the window before`
}

export function clockText(iso: string, zone: string): string {
  return new Intl.DateTimeFormat("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone: zone,
  }).format(new Date(iso))
}

export function moveText(move: Pick<SignalMove, "label" | "change">): string {
  return `${move.label} ${move.change}`
}

export function movePrompts(
  move: Pick<SignalMove, "service" | "label" | "change" | "since">,
  zone: string
): { investigate: string; ask: string } {
  const since =
    move.since === undefined ? "" : ` since ${clockText(move.since, zone)}`
  const investigate =
    move.change === "new"
      ? `Why did ${move.service} start reporting ${move.label}${since}?`
      : `Why is ${move.service} ${move.label} ${move.change}${since}?`
  return {
    investigate,
    ask: `How did ${move.service} ${move.label} change against the window before?`,
  }
}

const kindWords = { ask: null, investigate: "Investigate", revise: "Change" }

export function suggestionWord(suggestion: Pick<Suggested, "kind">) {
  return kindWords[suggestion.kind]
}

export function followUpQuestions(
  suggestions: readonly Pick<Suggested, "kind" | "text">[]
): { label: string; prompt: string }[] {
  return suggestions
    .filter((suggestion) => suggestion.kind === "ask")
    .map((suggestion) => ({ label: suggestion.text, prompt: suggestion.text }))
}

export type SuggestionStart =
  | { kind: "ask" | "investigate"; prompt: string }
  | { kind: "revise"; prompt: string; dashboardId: string }

export function suggestionStart(suggestion: Suggested): SuggestionStart {
  if (suggestion.kind === "revise") {
    return suggestion.dashboard === undefined
      ? { kind: "ask", prompt: suggestion.text }
      : {
          kind: "revise",
          prompt: suggestion.text,
          dashboardId: suggestion.dashboard.id,
        }
  }
  return { kind: suggestion.kind, prompt: suggestion.text }
}
