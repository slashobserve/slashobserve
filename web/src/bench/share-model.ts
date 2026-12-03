import type { components } from "@/api/schema.gen"

type SharePreview = components["schemas"]["SharePreview"]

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

const notSharedWords: Record<SharePreview["not_shared"][number], string> = {
  chat: "the rest of this chat",
  steps: "the run's steps and reads",
  ledger: "the hypothesis ledger",
  unverified: "the grounding check",
  usage: "the run's cost",
}

export function notSharedText(items: SharePreview["not_shared"]): string {
  if (items.length === 0) return "Everything above is shared."
  const words = items.map((item) => notSharedWords[item])
  const last = words.pop()
  const list =
    words.length === 0 || last === undefined
      ? (last ?? "")
      : `${words.join(", ")} and ${last}`
  return `Not shared: ${list}; only you and Admins read them.`
}

export function restrictedText(
  restricted: SharePreview["restricted"]
): string | null {
  if (restricted === null) return null
  const evidence =
    restricted.evidence.length === 0
      ? "The run read a datasource only Admins can query"
      : `${restricted.evidence
          .map((id) => id.replace(/^evidence-/, "E"))
          .join(
            ", "
          )} ${restricted.evidence.length === 1 ? "reads" : "read"} a datasource only Admins can query`
  const people = restricted.readers_without_access
  const readers =
    people === 0
      ? ""
      : `; ${people === 1 ? "1 person" : `${people} people`} in the thread cannot read it`
  return restricted.refused
    ? `${evidence}${readers}. It can be shared only where only Admins read, so it stays here.`
    : `${evidence}${readers}.`
}
