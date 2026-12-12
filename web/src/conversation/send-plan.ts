import type { ObserveInput, ObserveTurn } from "@/observe/queries"
import type { SlashCommand } from "@/chat/slash-commands"

import type { Anchor } from "./anchor"
import type { RunKind } from "./composer-kind"
import { withContext, type ContextRef } from "./context-refs"
import { storeOf, type Delivery, type Place } from "./delivery"
import type { ChatTarget } from "./post-chat-message"
import type { AgentRef } from "./responder"

const subjectKinds = [
  "dashboard",
  "observation",
  "annotation",
  "proposal",
] as const

export type Subject = { kind: (typeof subjectKinds)[number]; id: string }

export type SpotTarget = { anchor?: Anchor; panelId?: string; blockId?: string }

export type PageCommand = SlashCommand

export type Draft = {
  body: string
  clientId: string
  command?: PageCommand | null
  kind?: RunKind | null
  queues?: boolean
  target?: SpotTarget | undefined
  replyToId?: string | undefined
  range?: { from: string; to: string } | undefined
  scope?: TurnScope | undefined
  context?: readonly ContextRef[] | undefined
  toChosen?: boolean
  outside?: boolean
  unrun?: boolean
  pick?: AgentRef | null
}

export type TurnScope = Pick<
  ObserveTurn,
  "from" | "to" | "timeZone" | "asOf" | "datasourceUids" | "services"
>

export type Opens = "chat" | "same"

export type Send =
  | {
      via: "thread.open"
      target: string
      body: string
      to?: Delivery["to"]
      clientId: string
      anchor?: Anchor
      panelId?: string
      blockId?: string
      context?: ContextRef[]
    }
  | {
      via: "thread.reply"
      threadId: string
      body: string
      to?: Delivery["to"]
      clientId: string
      blockId?: string
      replyToId?: string
      context?: ContextRef[]
    }
  | { via: "thread.apply"; threadId: string; answerId: string }
  | { via: "chat.turn"; input: ObserveInput; opens: Opens }
  | {
      via: "chat.queue"
      chatId: string
      threadId?: string
      prompt: string
      kind: RunKind
      context?: ContextRef[]
    }
  | {
      via: "chat.post"
      target: ChatTarget
      threadId?: string
      prompt: string
      kind: "ask" | "investigate"
      clientId: string
      context?: ContextRef[]
    }

export type Planned = Send | { error: string }

export const noteToSelfText =
  "A message only you can see has to go to the agent."
export const noSubjectText =
  "Open a dashboard or an observation to write to the team."

export function threadTargetOf(subject: Subject): string {
  return `${subject.kind}:${subject.id}`
}

export function subjectOf(target: string): Subject | null {
  const at = target.indexOf(":")
  const kind = subjectKinds.find((known) => known === target.slice(0, at))
  const id = target.slice(at + 1)
  return kind === undefined || id === "" ? null : { kind, id }
}

function subjectFields(subject: Subject | null): Partial<ObserveTurn> {
  switch (subject?.kind) {
    case "dashboard":
      return { dashboardId: subject.id }
    case "observation":
      return { observationId: subject.id }
    default:
      return {}
  }
}

function spotFields(
  subject: Subject | null,
  target: SpotTarget | undefined
): Partial<ObserveTurn> {
  if (subject === null || target === undefined) return {}
  const fields: Partial<ObserveTurn> = {}
  if (subject.kind === "dashboard" && target.panelId !== undefined) {
    fields.panelId = target.panelId
  }
  if (target.anchor !== undefined) fields.anchor = target.anchor
  if (subject.kind === "observation" && target.blockId !== undefined) {
    fields.blockId = target.blockId
  }
  return fields
}

function chatOf(place: Place): string | null {
  if (place.kind === "chat") return place.chatId
  if (place.kind === "canvas" && place.tool === "ask") return place.chatId
  return null
}

function threadOf(place: Place): string | undefined {
  return place.kind === "chat" ? place.threadId : undefined
}

function turnInput(place: Place, subject: Subject | null, draft: Draft): Send {
  const chatId = chatOf(place)
  const threadId = threadOf(place)
  const chat = {
    ...(chatId === null ? {} : { chatId }),
    ...(threadId === undefined ? {} : { threadId }),
  }
  const opens: Opens = chatId === null && subject === null ? "chat" : "same"
  const base = { prompt: draft.body, clientId: draft.clientId }
  const scope = chatId === null ? (draft.scope ?? {}) : {}
  switch (draft.command ?? null) {
    case "import":
      return {
        via: "chat.turn",
        input: { ...base, kind: "ask" },
        opens: "chat",
      }
    case "investigate": {
      const input: ObserveInput = {
        ...base,
        ...chat,
        kind: "investigate",
        ...subjectFields(subject),
        ...(subject?.kind === "dashboard" && draft.target?.panelId
          ? { panelId: draft.target.panelId }
          : {}),
        ...scope,
        ...(draft.range ?? {}),
        ...withContext(draft.context),
      }
      return { via: "chat.turn", input, opens }
    }
    case null: {
      const input: ObserveInput = {
        ...base,
        ...chat,
        kind: "ask",
        ...subjectFields(subject),
        ...spotFields(subject, draft.target),
        ...scope,
        ...(draft.range ?? {}),
        ...withContext(draft.context),
      }
      return { via: "chat.turn", input, opens }
    }
  }
}

function asRevise(send: Send): Send {
  if (send.via !== "chat.turn" || !("prompt" in send.input)) return send
  const { input } = send
  if (input.dashboardId === undefined) return send
  const revise: ObserveInput = {
    kind: "revise",
    prompt: input.prompt,
    dashboardId: input.dashboardId,
    ...(input.chatId === undefined ? {} : { chatId: input.chatId }),
    ...(input.threadId === undefined ? {} : { threadId: input.threadId }),
    ...(input.clientId === undefined ? {} : { clientId: input.clientId }),
    ...(input.timeZone === undefined ? {} : { timeZone: input.timeZone }),
    ...(input.datasourceUids === undefined
      ? {}
      : { datasourceUids: input.datasourceUids }),
    ...(input.services === undefined ? {} : { services: input.services }),
    ...withContext(input.context),
  }
  return { via: "chat.turn", input: revise, opens: send.opens }
}

function threadFields(threadId: string | undefined): { threadId?: string } {
  return threadId === undefined ? {} : { threadId }
}

function postedKind(send: Send): "ask" | "investigate" | null {
  if (send.via !== "chat.turn") return null
  const { kind } = send.input
  return kind === "ask" || kind === "investigate" ? kind : null
}

function withPick(send: Send, pick: AgentRef | null): Send {
  if (pick === null || send.via !== "chat.turn") return send
  if (send.input.kind === "revise") return send
  return { ...send, input: { ...send.input, agent: pick } }
}

function postTarget(
  chatId: string | null,
  subject: Subject | null,
  draft: Draft
): ChatTarget | null {
  if (chatId !== null) {
    return draft.outside === true || draft.unrun === true ? { chatId } : null
  }
  if (draft.unrun !== true) return null
  if (subject === null) return { subject: { kind: "home" } }
  return subject.kind === "annotation"
    ? null
    : { subject: { kind: subject.kind, id: subject.id } }
}

function chatTurn(place: Place, subject: Subject | null, draft: Draft): Send {
  const command = draft.command ?? null
  const turn = turnInput(place, subject, draft)
  const send =
    draft.kind === "revise" && command === null ? asRevise(turn) : turn
  const chatId = chatOf(place)
  const kind = postedKind(send)
  const target = postTarget(chatId, subject, draft)
  if (target !== null && command !== "import" && kind !== null) {
    return {
      via: "chat.post",
      target,
      ...threadFields(threadOf(place)),
      prompt: draft.body,
      kind,
      clientId: draft.clientId,
      ...withContext(draft.context),
    }
  }
  if (
    draft.queues !== true ||
    chatId === null ||
    command === "import" ||
    send.via !== "chat.turn"
  ) {
    return chatId === null && command !== "import"
      ? withPick(send, draft.pick ?? null)
      : send
  }
  return {
    via: "chat.queue",
    chatId,
    ...threadFields(threadOf(place)),
    prompt: draft.body,
    kind: send.input.kind,
    ...withContext(draft.context),
  }
}

function namedRecipient(
  place: Place,
  delivery: Delivery,
  draft: Draft
): { to?: Delivery["to"] } {
  const serverDecides = place.kind === "thread" && draft.toChosen !== true
  return serverDecides ? {} : { to: delivery.to }
}

function threadSend(
  place: Place,
  subject: Subject | null,
  delivery: Delivery,
  draft: Draft
): Planned {
  const recipient = namedRecipient(place, delivery, draft)
  if (place.kind === "thread" && place.threadId !== null) {
    return {
      via: "thread.reply",
      threadId: place.threadId,
      body: draft.body,
      ...recipient,
      clientId: draft.clientId,
      ...(draft.target?.blockId === undefined
        ? {}
        : { blockId: draft.target.blockId }),
      ...(draft.replyToId === undefined ? {} : { replyToId: draft.replyToId }),
      ...withContext(draft.context),
    }
  }
  if (subject === null) return { error: noSubjectText }
  const target = draft.target ?? {}
  return {
    via: "thread.open",
    target: threadTargetOf(subject),
    body: draft.body,
    ...recipient,
    clientId: draft.clientId,
    ...(target.anchor === undefined ? {} : { anchor: target.anchor }),
    ...(subject.kind === "dashboard" && target.panelId !== undefined
      ? { panelId: target.panelId }
      : {}),
    ...(subject.kind === "observation" && target.blockId !== undefined
      ? { blockId: target.blockId }
      : {}),
    ...withContext(draft.context),
  }
}

export function planSend(
  place: Place,
  subject: Subject | null,
  delivery: Delivery,
  draft: Draft
): Planned {
  switch (storeOf(delivery)) {
    case null:
      return { error: noteToSelfText }
    case "thread":
      return threadSend(place, subject, delivery, draft)
    case "chat":
      return chatTurn(place, subject, draft)
  }
}

export function planRevise(
  place: Place,
  subject: Subject | null,
  answerId: string,
  clientId: string
): Planned {
  if (subject?.kind !== "dashboard") {
    return { error: "Only a dashboard can be revised." }
  }
  if (place.kind === "thread" && place.threadId !== null) {
    return {
      via: "thread.apply",
      threadId: place.threadId,
      answerId,
    }
  }
  const chatId = chatOf(place)
  const threadId = threadOf(place)
  return {
    via: "chat.turn",
    input: {
      kind: "revise",
      appliesFindingId: answerId,
      dashboardId: subject.id,
      clientId,
      ...(chatId === null ? {} : { chatId }),
      ...(threadId === undefined ? {} : { threadId }),
    },
    opens: "same",
  }
}
