import type { components } from "@/api/schema.gen"
import { upperFirst } from "@/lib/text"
import { initials } from "@/shell/initials"

export type Actor = components["schemas"]["Actor"]

type AuthorMarkKind =
  | "person"
  | "observe-agent"
  | "saved-agent"
  | "client-agent"
  | "claude-agent"
  | "key-agent"
  | "a2a-agent"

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

export function clientMark(
  client: string,
  tint: PersonTint | null
): AuthorMarkModel {
  return {
    kind: /^claude\b/i.test(client) ? "claude-agent" : "client-agent",
    text: initials(client),
    tint,
  }
}

export function savedAgentMark(name: string): AuthorMarkModel {
  return { kind: "saved-agent", text: initials(name), tint: null }
}

export function keyAgentMark(name: string): AuthorMarkModel {
  return { kind: "key-agent", text: initials(name), tint: null }
}

export function a2aAgentMark(name: string): AuthorMarkModel {
  return { kind: "a2a-agent", text: initials(name), tint: null }
}

export function markOfAuthor(
  author: Pick<Actor, "kind" | "id" | "name">
): AuthorMarkModel {
  if (author.kind === "service_account") return keyAgentMark(author.name)
  return {
    kind: "person",
    text: initials(author.name),
    tint: personTint(author.id),
  }
}

export function isObserverActor(
  actor: Pick<Actor, "run_id"> & Partial<Pick<Actor, "agent">>
): boolean {
  const kind = actor.agent?.kind
  return kind === undefined ? actor.run_id !== null : kind === "builtin"
}

function isPersonThroughClient(
  actor: Pick<Actor, "run_id"> & Partial<Pick<Actor, "agent">>
): boolean {
  return actor.run_id === null && actor.agent?.kind === "mcp"
}

export function markOf(
  actor: Pick<Actor, "kind" | "id" | "name" | "origin" | "client" | "run_id"> &
    Partial<Pick<Actor, "agent">>
): AuthorMarkModel {
  if (isPersonThroughClient(actor)) return markOfAuthor(actor)
  const { agent } = actor
  switch (agent?.kind) {
    case "builtin":
      return observeAgentMark
    case "saved":
      return savedAgentMark(agent.name)
    case "service_account":
      return keyAgentMark(agent.name)
    case "a2a":
      return a2aAgentMark(agent.name)
    case "mcp":
      return clientMark(agent.name, personTint(actor.id))
    default:
      break
  }
  if (actor.run_id !== null) return observeAgentMark
  return markOfAuthor(actor)
}

type Acting = Pick<Actor, "acting_for" | "agent" | "run_id">

function actingPhrase(actor: Acting): string | null {
  const { agent } = actor
  if (agent === null) return null
  const person = actor.acting_for?.name ?? null
  switch (agent.kind) {
    case "builtin":
      return person === null ? null : `asked by ${person}`
    case "saved":
      return person === null ? "saved agent" : `${person}'s saved agent`
    case "service_account":
      return "service account"
    case "a2a":
      return "A2A agent"
    case "mcp":
      if (actor.run_id === null) return `via ${agent.client ?? agent.name}`
      return person === null ? "connected agent" : `${person}'s agent`
  }
}

export function actingLine(actor: Acting): string | null {
  const phrase = actingPhrase(actor)
  return phrase === null ? null : upperFirst(phrase)
}

export function actorText(actor: Acting & Pick<Actor, "label">): string {
  const phrase = actingPhrase(actor)
  return phrase === null ? actor.label : `${actor.label}, ${phrase}`
}
