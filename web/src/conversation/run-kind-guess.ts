import words from "../../../spec/route/words.json"

import type { RunKind } from "./composer-kind"

export { words }

export type Task =
  "" | "measure" | "logs" | "traces" | "incident" | "inventory" | "explain"

export type Question = {
  dashboard?: boolean
  panel?: boolean
  types?: readonly string[]
  text: string
}

const separator = /[^\p{L}\p{Nd}']+/u

class Words {
  readonly list: string[]
  readonly joined: string

  constructor(s: string) {
    this.list = s
      .toLowerCase()
      .split(separator)
      .filter((w) => w !== "")
      .map((w) => w.replace(/^'+|'+$/g, ""))
    this.joined = " " + this.list.join(" ") + " "
  }

  any(of: readonly string[]): boolean {
    return this.list.some((w) => of.includes(w))
  }

  phrase(of: readonly string[]): boolean {
    return of.some((p) => this.joined.includes(" " + p + " "))
  }

  asksMeaning(): boolean {
    const last = this.list[this.list.length - 1]
    return (
      this.phrase(["what does", "what do"]) &&
      last !== undefined &&
      words.meaningEnds.includes(last)
    )
  }
}

function hasAny(types: readonly string[], of: readonly string[]): boolean {
  return types.length === 0 || types.some((t) => of.includes(t))
}

function bySignal(w: Words, types: readonly string[]): Task {
  const logs = w.any(words.log) && hasAny(types, words.logTypes)
  const traces =
    (w.any(words.trace) || w.phrase(words.tracePhrases)) &&
    hasAny(types, words.traceTypes)
  const measure = w.any(words.measure) || w.phrase(words.measurePhrases)
  if (!logs && !traces && !measure) {
    return w.phrase(words.inventoryPhrases) ? "inventory" : ""
  }
  if (logs && traces) return ""
  if (traces) return "traces"
  if (logs) return "logs"
  return "measure"
}

export function classify(q: Question): Task {
  const w = new Words(q.text)
  if (w.list.length === 0 || w.any(words.write) || w.phrase(words.writePhrases))
    return ""
  if (w.any(words.incident) || w.phrase(words.incidentPhrases))
    return "incident"
  if ((q.dashboard === true || q.panel === true) && w.any(words.change))
    return "explain"
  if (w.any(words.explain) || w.phrase(words.explainPhrases) || w.asksMeaning())
    return "explain"
  return bySignal(w, q.types ?? [])
}

const inferAfterWords = 3
const politeLead = ["please", "can", "could", "would", "you"]

function asksForAChange(w: Words): boolean {
  const verb = w.list.find((word) => !politeLead.includes(word))
  return verb !== undefined && words.change.includes(verb)
}

export function inferredKind(input: {
  text: string
  dashboard: boolean
  allowed: readonly RunKind[]
}): RunKind | null {
  const w = new Words(input.text)
  if (w.list.length < inferAfterWords) return null
  const offered = (kind: RunKind) =>
    input.allowed.includes(kind) ? kind : null
  if (classify({ text: input.text }) === "incident")
    return offered("investigate")
  if (input.dashboard && asksForAChange(w)) return offered("revise")
  return null
}
