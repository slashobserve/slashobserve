import { describe, expect, it } from "vitest"

import {
  applyHint,
  applyLabel,
  panelCountTexts,
  proposalView,
  removalText,
  versionStepText,
} from "./proposal-model"

const author = { kind: "user" as const, id: "u1", name: "Ishan" }
const priya = { kind: "user" as const, id: "u2", name: "Priya" }

const open = {
  state: "open" as const,
  awaits: "requester" as const,
  waiting_for: { kind: "requester" as const, person: author },
  merged_version: null,
  closed_by: null,
  author,
}

describe("panelCountTexts", () => {
  it("lists only the counts that are not zero", () => {
    expect(
      panelCountTexts({ added: 2, changed: 1, removed: 1, moved: 0 })
    ).toEqual(["2 panels added", "1 panel changed", "1 panel removed"])
    expect(
      panelCountTexts({ added: 0, changed: 0, removed: 0, moved: 0 })
    ).toEqual([])
  })
})

describe("versionStepText", () => {
  it("reads from the latest version to the one a merge makes", () => {
    expect(
      versionStepText({ state: "open", latest_version: 7, target_version: 8 })
    ).toBe("version 7 → 8")
    expect(
      versionStepText({ state: "merged", latest_version: 8, target_version: 8 })
    ).toBe("version 8")
    expect(
      versionStepText({
        state: "discarded",
        latest_version: 7,
        target_version: null,
      })
    ).toBeNull()
  })
})

describe("removalText", () => {
  it("spells out a removal and the comments it takes", () => {
    expect(
      removalText({ id: "spans", title: "Error spans", comments: 2 }, 7)
    ).toBe(
      "This removes the panel “Error spans” and its 2 comments. They stay in version 7."
    )
    expect(removalText({ id: "spans", title: "", comments: null }, 7)).toBe(
      "This removes the panel “spans”."
    )
  })
})

describe("proposalView", () => {
  it("reads an own proposal as ready", () => {
    expect(proposalView(open, "u1")).toEqual({
      status: "Proposal ready",
      tone: "warning",
      note: "Nothing changes until you apply.",
    })
  })

  it("names who an editors proposal waits for", () => {
    const waiting = {
      ...open,
      awaits: "editors" as const,
      waiting_for: { kind: "editors" as const, person: priya },
    }
    expect(proposalView(waiting, "u1")).toEqual({
      status: "Waiting for Priya",
      tone: "warning",
      note: "You cannot edit this dashboard, so the proposal went to Priya, its editor, and to their Inbox.",
    })
    expect(
      proposalView(
        { ...waiting, waiting_for: { kind: "editors", person: null } },
        "u3"
      )
    ).toEqual({ status: "Waiting for an editor", tone: "warning", note: null })
  })

  it("reads a merged or withdrawn proposal", () => {
    expect(
      proposalView({ ...open, state: "merged", merged_version: 8 }, "u1").status
    ).toBe("Applied as version 8")
    expect(
      proposalView({ ...open, state: "discarded", closed_by: author }, "u1")
        .status
    ).toBe("Withdrawn")
    expect(
      proposalView({ ...open, state: "discarded", closed_by: priya }, "u1")
        .status
    ).toBe("Discarded")
  })
})

describe("applyLabel and applyHint", () => {
  it("names the version an apply makes", () => {
    expect(applyLabel({ target_version: 8 })).toBe("Apply as version 8")
    expect(applyLabel({ target_version: null })).toBe("Apply")
  })

  it("explains when an apply needs the proposal page", () => {
    expect(applyHint({ mergeability: "current" })).toBeNull()
    expect(applyHint({ mergeability: "behind_clean" })).toBeNull()
    expect(applyHint({ mergeability: "behind_conflicting" })).toMatch(
      /choose what to keep/
    )
  })
})
