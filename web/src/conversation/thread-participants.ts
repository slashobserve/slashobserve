import { markOf, type Actor, type AuthorMarkModel } from "@/lib/author"

export type Participant = { key: string; mark: AuthorMarkModel; label: string }

function participantOf(actor: Actor): Participant {
  const mark = markOf(actor)
  switch (mark.kind) {
    case "observe-agent":
      return { key: "observe-agent", mark, label: "Observer" }
    case "saved-agent":
    case "key-agent":
    case "a2a-agent":
      return {
        key: `agent:${actor.agent?.kind ?? actor.kind}:${actor.agent?.name ?? actor.id}`,
        mark,
        label: actor.agent?.name ?? actor.name,
      }
    case "client-agent":
    case "claude-agent":
      return {
        key: `agent:${actor.kind}:${actor.id}:${actor.client ?? ""}`,
        mark,
        label: actor.origin === "mcp" ? (actor.client ?? "MCP") : actor.name,
      }
    case "person":
      return { key: `person:${actor.id}`, mark, label: actor.name }
  }
}

export function threadParticipantsOf(actors: readonly Actor[]): Participant[] {
  const seen = new Map<string, Participant>()
  for (const actor of actors) {
    const participant = participantOf(actor)
    if (!seen.has(participant.key)) seen.set(participant.key, participant)
  }
  return [...seen.values()]
}

export function participantsLabel(
  participants: readonly Pick<Participant, "label">[]
): string {
  return `In this discussion: ${participants.map((item) => item.label).join(", ")}`
}
