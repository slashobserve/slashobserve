import type { ShareTo } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { threadTargetOf, type Subject } from "@/conversation/send-plan"

type SharePreview = components["schemas"]["SharePreview"]
type ShareTargetList = components["schemas"]["ShareTargetList"]
type NotChecked = components["schemas"]["FindingNotChecked"]

export type SharePick = ShareTo | { observation: "choose" }

export function shareTargetText(target: SharePreview["target"]): string {
  const place =
    target.kind === "dashboard" ? "the dashboard" : "the observation"
  if (target.new_thread) {
    return target.on_the_page
      ? `a new thread on ${place}, and onto its page`
      : `a new thread on ${place}`
  }
  return `the thread on ${place}`
}

function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`
}

export function sharedSummary(
  shared: Pick<SharePreview["shared"], "claims" | "evidence">
): string {
  const parts: string[] = []
  if (shared.claims.length > 0)
    parts.push(plural(shared.claims.length, "claim"))
  const evidence = shared.evidence.length
  if (evidence === 1) parts.push("evidence E1")
  else if (evidence > 1) parts.push(`evidence E1 to E${evidence}`)
  return parts.length === 0 ? "The answer only" : parts.join(" · ")
}

export function previewSummary(
  shared: Pick<
    SharePreview["shared"],
    "claims" | "evidence" | "checked" | "not_checked"
  >,
  names: ReadonlyMap<string, string>
): string {
  const parts = [sharedSummary(shared)]
  if (shared.checked.length > 0) {
    parts.push(
      `Checked ${shared.checked.map((uid) => names.get(uid) ?? uid).join(", ")}`
    )
  }
  if (shared.not_checked.length > 0) {
    parts.push(
      `Not checked ${shared.not_checked.map((item) => notCheckedName(item, names)).join(", ")}`
    )
  }
  return parts.join(" · ")
}

function notCheckedName(
  item: NotChecked,
  names: ReadonlyMap<string, string>
): string {
  return item.datasource !== null && item.name === item.datasource
    ? (names.get(item.datasource) ?? item.name)
    : item.name
}

const notSharedWords: Record<SharePreview["not_shared"][number], string> = {
  chat: "Your earlier run and follow-ups in this chat",
  steps: "The run's steps and the reads behind them",
  ledger: "The hypothesis ledger",
  unverified: "The grounding check's list",
  usage: "The run's cost",
}

function evidenceLabel(id: string): string {
  return id.replace(/^evidence-/, "E")
}

function people(count: number): string {
  return count === 1 ? "1 person" : `${count} people`
}

export function notSharedItems(
  preview: Pick<SharePreview, "not_shared" | "restricted">,
  names: ReadonlyMap<string, string>
): string[] {
  const items = preview.not_shared.map((item) => notSharedWords[item])
  const restricted = preview.restricted
  if (
    restricted === null ||
    restricted.refused ||
    restricted.evidence.length === 0
  ) {
    return items
  }
  const evidence = restricted.evidence.map(evidenceLabel).join(", ")
  const from =
    restricted.datasources.length === 0
      ? ""
      : ` from ${restricted.datasources.map((uid) => names.get(uid) ?? uid).join(", ")}`
  const readers = restricted.readers_without_access
  const who =
    readers === 0
      ? "only Admins can read it"
      : `${people(readers)} in the thread cannot read it`
  return [...items, `${evidence}${from}: ${who}`]
}

export function restrictedText(
  restricted: SharePreview["restricted"]
): string | null {
  if (restricted === null) return null
  const evidence =
    restricted.evidence.length === 0
      ? "The run read a datasource only Admins can query"
      : `${restricted.evidence
          .map(evidenceLabel)
          .join(
            ", "
          )} ${restricted.evidence.length === 1 ? "reads" : "read"} a datasource only Admins can query`
  const count = restricted.readers_without_access
  const readers =
    count === 0 ? "" : `; ${people(count)} in the thread cannot read it`
  return restricted.refused
    ? `${evidence}${readers}. It can be shared only where only Admins read, so it stays here.`
    : `${evidence}${readers}.`
}

export type ShareTargetChoice = {
  value: string
  label: string
  disabled: boolean
}

export function shareTargetChoices(
  list: Pick<ShareTargetList, "targets">
): ShareTargetChoice[] {
  return list.targets.map((target) => ({
    value: target.observation_id,
    label: target.refused
      ? `Observation: ${target.title} (cannot take this answer)`
      : `Observation: ${target.title}`,
    disabled: target.refused,
  }))
}

export function refusedTargetsText(
  list: Pick<ShareTargetList, "targets" | "restricted">
): string | null {
  const refused = list.targets.filter((target) => target.refused).length
  if (list.restricted === null || refused === 0) return null
  const why = list.restricted.run_read
    ? "This answer read data only Admins can query"
    : "This answer's evidence reads a datasource only Admins can query"
  const open = list.targets.length - refused
  return open === 0
    ? `${why}, so it can be shared only into an observation only Admins read, and none of these is one.`
    : `${why}, so it can be shared only into an observation only Admins read; the others are unavailable.`
}

type ShareRun = {
  id: string
  status: string
  investigation: boolean
  requested_by: { id: string }
}

export function latestOwnAnswer(
  turns: readonly ShareRun[],
  viewerId: string
): string | null {
  return (
    turns.findLast(
      (turn) =>
        turn.requested_by.id === viewerId &&
        turn.status === "succeeded" &&
        !turn.investigation
    )?.id ?? null
  )
}

type ShareableRequest = {
  dashboard_id: string | null
  subject_observation_id: string | null
  shared_thread_id: string | null
  finding: { observation_id: string | null } | null | undefined
}

export type HeaderShare =
  { pick: SharePick; target: string | null } | { reason: string }

export const noAnswerToShare = "There is no answer of yours to share yet."

export function headerShare(
  request: ShareableRequest,
  about: Subject | null
): HeaderShare {
  const finding = request.finding
  if (finding == null) return { reason: noAnswerToShare }
  if (request.shared_thread_id !== null) {
    return {
      reason:
        "This answer is already shared; its menu opens the thread or withdraws it.",
    }
  }
  const saved = {
    reason: "This answer is saved in an observation, where the team reads it.",
  }
  const subject: Subject | null =
    request.dashboard_id === null
      ? about
      : { kind: "dashboard", id: request.dashboard_id }
  const asked: Subject | null =
    request.subject_observation_id === null
      ? subject
      : { kind: "observation", id: request.subject_observation_id }
  if (asked === null) {
    return finding.observation_id === null
      ? { pick: { observation: "choose" }, target: null }
      : saved
  }
  const shareable =
    finding.observation_id === null ||
    (request.subject_observation_id !== null &&
      finding.observation_id !== request.subject_observation_id)
  return shareable ? { pick: {}, target: threadTargetOf(asked) } : saved
}

export const shareNoteLimit = 500

export function shareNote(text: string): { note?: string } {
  const note = text.replace(/\s+/g, " ").trim()
  return note === "" ? {} : { note }
}
