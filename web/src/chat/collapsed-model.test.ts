import { describe, expect, it } from "vitest"

import { collapsedMetaText, collapsesTurn } from "./collapsed-model"

const done = { status: "succeeded" as const, result_kind: "answer" }
const where = {
  behind: 1,
  earlierOnLoad: true,
  opened: false,
  expanded: false,
}

describe("collapsesTurn", () => {
  it("folds an earlier finished run", () => {
    expect(collapsesTurn(done, where)).toBe(true)
  })

  it("keeps the latest, the opened, an expanded, a failed run and a proposal", () => {
    expect(collapsesTurn(done, { ...where, behind: 0 })).toBe(false)
    expect(collapsesTurn(done, { ...where, opened: true })).toBe(false)
    expect(collapsesTurn(done, { ...where, expanded: true })).toBe(false)
    expect(collapsesTurn({ ...done, status: "failed" }, where)).toBe(false)
    expect(collapsesTurn({ ...done, result_kind: "proposal" }, where)).toBe(
      false
    )
  })

  it("keeps the run just read until two newer ones follow it", () => {
    const fresh = { ...where, earlierOnLoad: false }
    expect(collapsesTurn(done, fresh)).toBe(false)
    expect(collapsesTurn(done, { ...fresh, behind: 2 })).toBe(true)
  })
})

describe("collapsedMetaText", () => {
  it("joins steps, time and claims", () => {
    expect(collapsedMetaText({ steps: 3, took: "4s", claims: 3 })).toBe(
      "3 steps · 4s · 3 claims"
    )
    expect(collapsedMetaText({ steps: 1, claims: 1 })).toBe("1 step · 1 claim")
    expect(collapsedMetaText({ took: "4s", claims: 0 })).toBe("4s")
  })
})
