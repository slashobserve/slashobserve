import { describe, expect, it } from "vitest"

import {
  answerMetaText,
  citesEvidence,
  coverageLineText,
  evidenceNumeral,
  isSharedAsk,
  shownStepMarks,
  stepMarks,
  stepsLabel,
} from "./thread-answer-model"

describe("evidenceNumeral", () => {
  it("keeps only the number of an evidence label", () => {
    expect(evidenceNumeral("E2")).toBe("2")
    expect(evidenceNumeral("E12")).toBe("12")
  })

  it("keeps a label that is not numbered", () => {
    expect(evidenceNumeral("evidence-x")).toBe("evidence-x")
  })
})

describe("citesEvidence", () => {
  const claim = { text: "a", figures: [], evidence: [], inferred: false }

  it("is false when no stated claim names a panel", () => {
    expect(citesEvidence([])).toBe(false)
    expect(citesEvidence([claim])).toBe(false)
    expect(
      citesEvidence([{ ...claim, inferred: true, evidence: ["evidence-1"] }])
    ).toBe(false)
  })

  it("is true when a stated claim names a panel", () => {
    expect(citesEvidence([claim, { ...claim, evidence: ["evidence-2"] }])).toBe(
      true
    )
  })
})

describe("answerMetaText", () => {
  it("counts the steps and adds the time taken", () => {
    expect(answerMetaText(9, "21s")).toBe("9 steps · 21s")
    expect(answerMetaText(1, undefined)).toBe("1 step")
  })
})

describe("coverageLineText", () => {
  it("joins the window, what was checked and what was not by name", () => {
    expect(
      coverageLineText(
        {
          checked: ["p1", "c1"],
          checked_datasources: [
            { uid: "p1", name: "prom" },
            { uid: "c1", name: null },
          ],
          not_checked: [
            {
              name: "l1",
              datasource: "l1",
              datasource_name: "loki",
              reason: "no_match",
              note: null,
            },
            {
              name: "payment logs",
              datasource: null,
              reason: "out_of_scope",
              note: null,
            },
          ],
        },
        "20:19 to 20:52"
      )
    ).toBe(
      "Window 20:19 to 20:52 · Checked prom, c1 · Not checked loki, payment logs"
    )
  })

  it("leaves out the parts it has nothing for", () => {
    expect(coverageLineText({ checked: ["p1"] }, null)).toBe("Checked p1")
    expect(coverageLineText({}, null)).toBeNull()
  })
})

describe("isSharedAsk", () => {
  it("marks a run shared into a thread that a mention did not start", () => {
    expect(isSharedAsk({ shared_thread_id: "t1", trigger: "person" })).toBe(
      true
    )
    expect(isSharedAsk({ shared_thread_id: null, trigger: "person" })).toBe(
      false
    )
    expect(isSharedAsk({ shared_thread_id: "t1", trigger: "mention" })).toBe(
      false
    )
  })
})

describe("stepMarks", () => {
  it("marks each step by its status and the step in progress", () => {
    expect(stepMarks([{ status: "ok" }, { status: "error" }], true)).toEqual([
      "ok",
      "error",
      "live",
    ])
    expect(stepMarks([{ status: "ok" }], false)).toEqual(["ok"])
  })

  it("keeps only the latest marks", () => {
    const steps = Array.from({ length: 40 }, () => ({ status: "ok" as const }))
    const marks = stepMarks(steps, true)
    expect(marks).toHaveLength(shownStepMarks)
    expect(marks.at(-1)).toBe("live")
  })
})

describe("stepsLabel", () => {
  it("says how many steps ran and whether one is in progress", () => {
    expect(stepsLabel(1, false)).toBe("1 step")
    expect(stepsLabel(6, true)).toBe("6 steps, working on the next")
  })
})
