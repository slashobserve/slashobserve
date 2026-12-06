import type { components } from "@/api/schema.gen"
import type { ContextChip } from "@/chat/context-chips"
import { mentionSegments } from "@/comments/mentions"

import type { Subject } from "./send-plan"
import type { Thing, ThingToken } from "./tokens"

export type ContextRef = components["schemas"]["ContextRefInput"]

type Covered = Pick<Thing, "kind" | "id"> & Partial<Pick<Thing, "datasource">>

function refOf(thing: Covered, subject: Subject | null): ContextRef | null {
  switch (thing.kind) {
    case "panel":
      return subject?.kind === "dashboard"
        ? { kind: "panel", id: thing.id, parent_id: subject.id }
        : null
    case "service": {
      const parent = thing.datasource
      if (parent === undefined) return { kind: "service", id: thing.id }
      const prefix = `${parent}/`
      const name = thing.id.startsWith(prefix)
        ? thing.id.slice(prefix.length)
        : thing.id
      return { kind: "service", id: name, parent_id: parent }
    }
    default:
      return { kind: thing.kind, id: thing.id }
  }
}

function keyOf(ref: ContextRef): string {
  return [ref.kind, ref.id ?? "", ref.parent_id ?? ""].join("\u0000")
}

function mentionRefs(body: string): ContextRef[] {
  return mentionSegments(body).flatMap((segment): ContextRef[] => {
    if (segment.kind !== "mention") return []
    const { kind, id } = segment.ref
    return [{ kind: kind === "user" ? "person" : "agent", id }]
  })
}

export function contextRefs(input: {
  chips: readonly ContextChip[]
  tokens: readonly ThingToken[]
  subject: Subject | null
  window: { from: string; to: string } | null
  mentions?: string
}): ContextRef[] {
  const covered: Covered[] = input.chips.flatMap((chip) =>
    chip.covers === undefined ? [] : [chip.covers]
  )
  const named: Covered[] = input.tokens.map((token) => token.thing)
  const refs: ContextRef[] = []
  const seen = new Set<string>()
  for (const thing of [...covered, ...named]) {
    const ref = refOf(thing, input.subject)
    if (ref === null || seen.has(keyOf(ref))) continue
    seen.add(keyOf(ref))
    refs.push(ref)
  }
  for (const ref of mentionRefs(input.mentions ?? "")) {
    if (!seen.has(keyOf(ref))) {
      seen.add(keyOf(ref))
      refs.push(ref)
    }
  }
  if (input.window !== null) {
    refs.push({ kind: "time_range", ...input.window })
  }
  return refs
}

export function withContext(refs: readonly ContextRef[] | undefined): {
  context?: ContextRef[]
} {
  return refs === undefined || refs.length === 0 ? {} : { context: [...refs] }
}

export function refInputOf(
  ref: components["schemas"]["ContextRef"]
): ContextRef {
  return {
    kind: ref.kind,
    ...(ref.id === null ? {} : { id: ref.id }),
    ...(ref.parent_id === null ? {} : { parent_id: ref.parent_id }),
    ...(ref.from === null ? {} : { from: ref.from }),
    ...(ref.to === null ? {} : { to: ref.to }),
  }
}

const kindWords: Record<ContextRef["kind"], string> = {
  dashboard: "Dashboard",
  panel: "Panel",
  observation: "Observation",
  saved_search: "Saved search",
  datasource: "Datasource",
  service: "Service",
  time_range: "Time range",
  person: "Person",
  agent: "Agent",
}

export function contextLabel(ref: components["schemas"]["ContextRef"]): {
  label: string
  title: string
} {
  const label =
    ref.kind === "time_range"
      ? `${ref.from ?? ""} to ${ref.to ?? ""}`
      : ref.name === ""
        ? (ref.id ?? "")
        : ref.name
  return { label, title: `${kindWords[ref.kind]}: ${label}` }
}
