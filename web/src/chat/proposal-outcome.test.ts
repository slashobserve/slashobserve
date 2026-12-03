import { describe, expect, it } from "vitest"

import { proposalOutcome } from "./proposal-outcome"

const proposal = {
  state: "succeeded" as const,
  result_kind: "proposal" as const,
  dashboard_title: "Checkout health",
  proposal_state: "open" as const,
  proposal_merged_version: null,
  proposal_withdrawn: false,
}

describe("proposalOutcome", () => {
  it.each([
    ["an open proposal", {}, "Proposal for Checkout health, waiting to apply"],
    [
      "an applied proposal",
      { proposal_state: "merged" as const, proposal_merged_version: 7 },
      "Proposal for Checkout health applied as version 7",
    ],
    [
      "a proposal whose version is gone",
      { proposal_state: "merged" as const },
      "Proposal for Checkout health applied",
    ],
    [
      "a proposal its author withdrew",
      { proposal_state: "discarded" as const, proposal_withdrawn: true },
      "Proposal for Checkout health withdrawn",
    ],
    [
      "a proposal an editor discarded",
      { proposal_state: "discarded" as const },
      "Proposal for Checkout health discarded",
    ],
    [
      "a proposal on a dashboard the reader no longer sees",
      { dashboard_title: null },
      "Proposal, waiting to apply",
    ],
  ])("says what became of %s", (_, change, text) => {
    expect(proposalOutcome({ ...proposal, ...change })).toBe(text)
  })

  it("says nothing for other runs or when the proposal is gone", () => {
    expect(proposalOutcome({ ...proposal, result_kind: "version" })).toBeNull()
    expect(proposalOutcome({ ...proposal, state: "running" })).toBeNull()
    expect(proposalOutcome({ ...proposal, proposal_state: null })).toBeNull()
  })
})
