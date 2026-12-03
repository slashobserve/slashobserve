import type { RequestSummary } from "@/observe/queries"

export function proposalOutcome(
  request: Pick<
    RequestSummary,
    | "state"
    | "result_kind"
    | "dashboard_title"
    | "proposal_state"
    | "proposal_merged_version"
    | "proposal_withdrawn"
  >
): string | null {
  if (request.state !== "succeeded" || request.result_kind !== "proposal")
    return null
  const subject =
    request.dashboard_title === null
      ? "Proposal"
      : `Proposal for ${request.dashboard_title}`
  const state = request.proposal_state ?? null
  if (state === null) return null
  if (state === "open") return `${subject}, waiting to apply`
  if (state === "merged") {
    const version = request.proposal_merged_version ?? null
    return version === null
      ? `${subject} applied`
      : `${subject} applied as version ${version}`
  }
  return request.proposal_withdrawn === true
    ? `${subject} withdrawn`
    : `${subject} discarded`
}
