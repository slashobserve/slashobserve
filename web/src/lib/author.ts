import type { components } from "@/api/schema.gen"
import { initials } from "@/shell/initials"

export type Actor = components["schemas"]["Actor"]

type AuthorMarkKind = "person" | "observe-agent" | "outside-agent"

export type PersonTint = 1 | 2 | 3 | 4 | 5 | 6

export type AuthorMarkModel = {
  kind: AuthorMarkKind
  text: string
  tint: PersonTint | null
}

const personTints: readonly PersonTint[] = [1, 2, 3, 4, 5, 6]

export function personTint(id: string): PersonTint {
  let sum = 0
  for (let i = 0; i < id.length; i++) sum += id.charCodeAt(i)
  return personTints[sum % personTints.length] ?? 1
}

export const observeAgentMark: AuthorMarkModel = {
  kind: "observe-agent",
  text: "/",
  tint: null,
}

export function markOfAuthor(
  author: Pick<Actor, "kind" | "id" | "name">
): AuthorMarkModel {
  if (author.kind === "service_account") {
    return { kind: "outside-agent", text: initials(author.name), tint: null }
  }
  return {
    kind: "person",
    text: initials(author.name),
    tint: personTint(author.id),
  }
}

export function markOf(
  actor: Pick<Actor, "kind" | "id" | "name" | "origin" | "client" | "run_id">
): AuthorMarkModel {
  if (actor.run_id !== null) return observeAgentMark
  if (actor.origin === "mcp") {
    return {
      kind: "outside-agent",
      text: initials(actor.client ?? "MCP"),
      tint: personTint(actor.id),
    }
  }
  return markOfAuthor(actor)
}

export function actingLine(
  actor: Pick<Actor, "acting_for" | "agent">
): string | null {
  const { agent } = actor
  if (agent === null) return null
  const person = actor.acting_for?.name ?? null
  switch (agent.kind) {
    case "builtin":
      return person === null ? null : `Asked by ${person}`
    case "saved":
      return person === null ? "Saved agent" : `${person}'s saved agent`
    case "connected":
      return person === null ? "Connected agent" : `${person}'s agent`
    case "a2a":
      return "A2A agent"
    case "mcp":
      return `Via ${agent.client ?? agent.name}`
  }
}
