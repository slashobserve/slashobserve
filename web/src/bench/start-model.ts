import type { components } from "@/api/schema.gen"

import { signalWindowOf, type ScopeDraft } from "./scope"

type SignalMove = components["schemas"]["SignalMove"]
type Suggested =
  components["schemas"]["SuggestedQuestions"]["suggestions"][number]

const minutesPer = { m: 1, h: 60, d: 1440 } as const
const shortestMinutes = 5
const longestMinutes = 1440

export function liveSignalWindow(
  draft: Pick<ScopeDraft, "from" | "to" | "asOf">
): string | null {
  if (draft.asOf !== null) return null
  const window = signalWindowOf(draft)
  if (window === undefined) return null
  const unit = window.slice(-1)
  if (unit !== "m" && unit !== "h" && unit !== "d") return null
  const minutes = Number(window.slice(0, -1)) * minutesPer[unit]
  return minutes >= shortestMinutes && minutes <= longestMinutes ? window : null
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
