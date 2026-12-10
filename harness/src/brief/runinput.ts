import type { RunInput } from "../protocol"
import { formatMinute, unixSeconds } from "./gofmt"
import { contextLine } from "./refs"

type Layers = RunInput["layers"]
type Message = Layers["thread"][number]
type Digest = Layers["siblings"][number]
type Card = NonNullable<Layers["subject"]>

export const threadLead =
  "The request was asked in this thread (earlier messages, oldest first):"

function utc(at: string): string {
  return formatMinute(unixSeconds(at)) + " UTC"
}

function moreLeftOut(n: number, what: string): string {
  return n > 0 ? `\n- ... and ${n} more ${what} left out` : ""
}

function shortened(n: number): string {
  return n > 0 ? " (shortened to fit)" : ""
}

export function definitionText(
  d: Layers["definition"],
  leftOut: number
): string {
  const parts = [`You are ${d.name}.`]
  if (d.kind === "saved_agent" && d.instructions !== "") {
    parts.push(`Your instructions:\n${d.instructions}${shortened(leftOut)}`)
  } else if (d.instructions !== "") {
    parts.push(d.instructions + shortened(leftOut))
  }
  if (d.scope !== "") {
    parts.push(d.scope)
  }
  return parts.join("\n\n")
}

function cardText(c: Card): string {
  const name =
    c.title !== "" && c.title !== c.id ? `${JSON.stringify(c.title)} ` : ""
  const parent = c.parent ? ` of ${c.parent}` : ""
  const head = `${c.kind} ${name}(id ${c.id}${parent})`
  const links = c.links.map(contextLine).join("\n")
  return [head, c.text, links === "" ? "" : "Linked:\n" + links]
    .filter((p) => p !== "")
    .join("\n")
}

export function subjectText(c: Layers["subject"], leftOut: number): string {
  return c === null ? "" : `Subject: ${cardText(c)}${shortened(leftOut)}`
}

export function causeText(c: Layers["cause"], leftOut: number): string {
  const lines: string[] = []
  if (c.wake !== null) {
    const w = c.wake
    lines.push(
      `Why you woke: the trigger ${JSON.stringify(w.trigger)} (rule ${w.rule}) fired at ${utc(w.at)} with the value ${w.value}, hop ${w.hop}.`
    )
  } else if (c.kind === "system") {
    lines.push("This run was started by the system, not by a person.")
  }
  return lines.length === 0 ? "" : lines.join("\n") + shortened(leftOut)
}

function messageLine(m: Message): string {
  const head = `[${m.id}] ${m.author}${m.digested ? " (shortened)" : ""}: ${m.body}`
  return m.reactions === "" ? head : `${head}\n(reactions: ${m.reactions})`
}

export function threadText(
  messages: readonly Message[],
  causeID: string,
  leftOut: number
): string {
  const earlier = messages.filter((m) => m.id !== causeID)
  if (earlier.length === 0 && leftOut === 0) {
    return ""
  }
  const more = leftOut > 0 ? `\n... ${leftOut} earlier messages left out` : ""
  return [threadLead, ...earlier.map(messageLine)].join("\n\n") + more
}

function digestLine(d: Digest): string {
  const status = [d.state, d.result_kind].filter((p) => p !== "").join(", ")
  const title = d.title === "" ? "" : ` - ${d.title}`
  return `- ${d.text}${status === "" ? "" : ` [${status}]`}${title} (thread ${d.thread_id})`
}

export function chatText(c: Layers["chat"], leftOut: number): string {
  const parts: string[] = []
  if (c.root !== null) {
    parts.push(
      "The thread is on this message in the chat:\n" + messageLine(c.root)
    )
  }
  if (c.digests.length > 0) {
    parts.push(
      "Other threads in this chat:\n" + c.digests.map(digestLine).join("\n")
    )
  }
  if (c.messages.length > 0) {
    parts.push(
      "Earlier in this chat (oldest first):\n" +
        c.messages.map(messageLine).join("\n\n")
    )
  }
  if (parts.length === 0) {
    return ""
  }
  return parts.join("\n\n") + moreLeftOut(leftOut, "entries")
}

export function siblingsText(
  digests: readonly Digest[],
  leftOut: number
): string {
  if (digests.length === 0) {
    return ""
  }
  return (
    "Related threads:\n" +
    digests.map(digestLine).join("\n") +
    moreLeftOut(leftOut, "threads")
  )
}

export function referencesText(
  cards: readonly Card[],
  leftOut: number
): string {
  if (cards.length === 0) {
    return ""
  }
  return (
    "Objects the request names:\n" +
    cards.map((c) => "- " + cardText(c).replaceAll("\n", "\n  ")).join("\n") +
    moreLeftOut(leftOut, "objects")
  )
}

export function changesText(lines: readonly string[], leftOut: number): string {
  if (lines.length === 0) {
    return ""
  }
  return (
    "What changed since you last looked:\n" +
    lines.map((l) => "- " + l).join("\n") +
    moreLeftOut(leftOut, "changes")
  )
}

export function runInputSystem(input: RunInput): string {
  return definitionText(input.layers.definition, input.left_out.definition)
}

export function runInputPrompt(input: RunInput): string {
  return input.layers.cause.message.body
}

export function runInputContext(input: RunInput): string {
  const { layers, left_out } = input
  return [
    subjectText(layers.subject, left_out.subject),
    causeText(layers.cause, left_out.cause),
    referencesText(layers.references, left_out.references),
    changesText(layers.changes, left_out.changes),
    siblingsText(layers.siblings, left_out.siblings),
    chatText(layers.chat, left_out.chat),
    threadText(layers.thread, layers.cause.message.id, left_out.thread),
  ]
    .filter((p) => p !== "")
    .join("\n\n")
}
