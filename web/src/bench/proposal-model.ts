import type { components } from "@/api/schema.gen"

type Proposal = components["schemas"]["Proposal"]
type PanelChange = components["schemas"]["ProposalPanelChange"]
type PanelCounts = components["schemas"]["ProposalPanelCounts"]

function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`
}

export function panelCountTexts(counts: PanelCounts): string[] {
  const parts: [number, string][] = [
    [counts.added, "added"],
    [counts.changed, "changed"],
    [counts.removed, "removed"],
    [counts.moved, "moved"],
  ]
  return parts
    .filter(([count]) => count > 0)
    .map(([count, verb]) => `${plural(count, "panel")} ${verb}`)
}

export function versionStepText(
  proposal: Pick<Proposal, "latest_version" | "target_version" | "state">
): string | null {
  if (proposal.target_version === null) return null
  if (proposal.state === "merged") return `version ${proposal.target_version}`
  return `version ${proposal.latest_version} → ${proposal.target_version}`
}

export const changeWords: Record<PanelChange["change"], string> = {
  added: "Added",
  changed: "Changed",
  removed: "Removed",
  moved: "Moved",
}

export function panelName(change: Pick<PanelChange, "title" | "id">): string {
  return change.title === "" ? change.id : change.title
}

export function removalText(
  change: Pick<PanelChange, "title" | "id" | "comments">,
  baseVersion: number
): string {
  const name = `the panel “${panelName(change)}”`
  const comments = change.comments ?? 0
  if (comments === 0) return `This removes ${name}.`
  return `This removes ${name} and its ${plural(comments, "comment")}. They stay in version ${baseVersion}.`
}

export type ProposalView = {
  status: string
  tone: "ok" | "warning" | "none"
  note: string | null
}

function waitingName(proposal: Pick<Proposal, "waiting_for">): string {
  const person = proposal.waiting_for?.person ?? null
  return person === null ? "an editor" : person.name
}

export function proposalView(
  proposal: Pick<
    Proposal,
    | "state"
    | "awaits"
    | "waiting_for"
    | "merged_version"
    | "closed_by"
    | "author"
  >,
  viewerId: string
): ProposalView {
  switch (proposal.state) {
    case "merged":
      return {
        status:
          proposal.merged_version === null
            ? "Applied"
            : `Applied as version ${proposal.merged_version}`,
        tone: "ok",
        note: null,
      }
    case "discarded":
      return {
        status:
          proposal.closed_by?.id === proposal.author.id
            ? "Withdrawn"
            : "Discarded",
        tone: "none",
        note: "Nothing changed on the dashboard.",
      }
    case "open":
      if (proposal.waiting_for?.kind === "editors") {
        const name = waitingName(proposal)
        return {
          status: `Waiting for ${name}`,
          tone: "warning",
          note:
            proposal.author.id === viewerId
              ? `You cannot edit this dashboard, so the proposal went to ${name === "an editor" ? "its editors" : `${name}, its editor`}, and to their Inbox.`
              : null,
        }
      }
      return {
        status: "Proposal ready",
        tone: "warning",
        note: "Nothing changes until you apply.",
      }
  }
}

export function applyLabel(proposal: Pick<Proposal, "target_version">): string {
  return proposal.target_version === null
    ? "Apply"
    : `Apply as version ${proposal.target_version}`
}

export function applyHint(
  proposal: Pick<Proposal, "mergeability">
): string | null {
  switch (proposal.mergeability) {
    case "behind_conflicting":
      return "The dashboard changed since this proposal. Open the proposal to choose what to keep."
    case "blocked":
      return "The dashboard changed in a way this proposal cannot merge onto. Ask for the change again."
    default:
      return null
  }
}
