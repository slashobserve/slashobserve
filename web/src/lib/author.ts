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

export function markOf(
  actor: Pick<Actor, "kind" | "id" | "name" | "origin" | "client" | "run_id"> &
    Partial<Pick<Actor, "agent">>
): AuthorMarkModel {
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
      return clientMark(
        actor.client ?? agent.client ?? "MCP",
        personTint(actor.id)
      )
    default:
      break
  }
  if (actor.run_id !== null) return observeAgentMark
  if (actor.origin === "mcp") {
    return clientMark(actor.client ?? "MCP", personTint(actor.id))
  }
  return markOfAuthor(actor)
}

function actingPhrase(
  actor: Pick<Actor, "acting_for" | "agent">
): string | null {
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
      return `via ${agent.client ?? agent.name}`
  }
}

export function actingLine(
  actor: Pick<Actor, "acting_for" | "agent">
): string | null {
  const phrase = actingPhrase(actor)
  return phrase === null ? null : upperFirst(phrase)
}

export function actorText(
  actor: Pick<Actor, "label" | "acting_for" | "agent">
): string {
  const phrase = actingPhrase(actor)
  return phrase === null ? actor.label : `${actor.label}, ${phrase}`
}

type NamedParty = {
  kind: "user" | "service_account" | "agent" | "person"
  id: string
  name: string
}

const observerName = "Observer"

function namedAgentMark(name: string): AuthorMarkModel {
  return name === observerName ? observeAgentMark : savedAgentMark(name)
}

export function markOfParty(party: NamedParty): AuthorMarkModel {
  switch (party.kind) {
    case "agent":
      return namedAgentMark(party.name)
    case "service_account":
      return keyAgentMark(party.name)
    case "user":
    case "person":
      return markOfAuthor({ kind: "user", id: party.id, name: party.name })
  }
}

export type Participant = components["schemas"]["Participant"]

export function markOfParticipant(participant: Participant): AuthorMarkModel {
  const tint = personTint(participant.id ?? participant.name)
  switch (participant.agent_kind) {
    case "builtin":
      return observeAgentMark
    case "saved":
      return savedAgentMark(participant.name)
    case "service_account":
      return keyAgentMark(participant.name)
    case "a2a":
      return a2aAgentMark(participant.name)
    case "mcp":
      return clientMark(participant.client ?? participant.name, tint)
    case null:
      break
  }
  switch (participant.kind) {
    case "agent":
      return savedAgentMark(participant.name)
    case "service_account":
      return keyAgentMark(participant.name)
    case "user":
      return { kind: "person", text: initials(participant.name), tint }
  }
}
