import { describe, expect, it } from "vitest"

import {
  budgetOf,
  budgetStepText,
  evidenceLabel,
  lastBudgetStep,
  queryResultText,
  runKindOf,
  runMetaText,
  runStateOf,
  stageMarks,
} from "./run-record"

const base = {
  dashboard_id: null,
  result_kind: "none" as const,
  build: null,
}

describe("runKindOf", () => {
  it("types a run as Ask, Investigate, Revise or Build", () => {
    expect(runKindOf({ ...base, kind: "investigate" })).toBe("Investigate")
    expect(runKindOf({ ...base, kind: "build" })).toBe("Ask")
    expect(runKindOf({ ...base, result_kind: "answer" })).toBe("Ask")
    expect(
      runKindOf({ ...base, dashboard_id: "d1", result_kind: "answer" })
    ).toBe("Ask")
    expect(runKindOf({ ...base, dashboard_id: "d1" })).toBe("Revise")
    expect(runKindOf({ ...base, proposal_id: "p1" })).toBe("Revise")
    expect(runKindOf({ ...base, result_kind: "version" })).toBe("Build")
  })
})

describe("runStateOf", () => {
  const running = {
    status: "running" as const,
    state: "running" as const,
    failure_code: null,
  }

  it("names the investigation's stage while it runs", () => {
    expect(
      runStateOf({ ...running, usage: { stage: "test" } }, "Investigate")
    ).toEqual({ word: "Testing", tone: "running" })
    expect(runStateOf(running, "Ask")).toEqual({
      word: "Running",
      tone: "running",
    })
    expect(runStateOf({ ...running, state: "canceling" }, "Ask").word).toBe(
      "Stopping"
    )
  })

  it("says how a run ended", () => {
    const ended = { status: "succeeded" as const, state: "succeeded" as const }
    expect(runStateOf({ ...ended, failure_code: null }, "Ask").word).toBe(
      "Answered"
    )
    expect(
      runStateOf({ ...ended, failure_code: null }, "Investigate").word
    ).toBe("Concluded")
    const failed = { status: "failed" as const, state: "failed" as const }
    expect(
      runStateOf({ ...failed, failure_code: "call_ceiling" }, "Ask")
    ).toEqual({ word: "Stopped at the limit", tone: "warning" })
    expect(
      runStateOf({ ...failed, failure_code: "daily_spend_limit" }, "Ask").word
    ).toBe("Not started")
    expect(
      runStateOf({ ...failed, failure_code: "canceled" }, "Ask").word
    ).toBe("Stopped")
    expect(
      runStateOf({ ...failed, failure_code: "provider_error" }, "Ask").tone
    ).toBe("critical")
  })
})

describe("stageMarks", () => {
  it("marks the stages before, at and after the current one", () => {
    expect(stageMarks("test", false)).toEqual([
      "done",
      "done",
      "current",
      "todo",
    ])
    expect(stageMarks(undefined, false)).toEqual([
      "current",
      "todo",
      "todo",
      "todo",
    ])
    expect(stageMarks("conclude", true)).toEqual([
      "done",
      "done",
      "done",
      "done",
    ])
  })
})

describe("the budget", () => {
  it("reads calls used against the limit and the ceiling", () => {
    expect(
      budgetOf({ calls_used: 18, call_limit: 24, call_ceiling: 40 })
    ).toEqual({
      used: 18,
      limit: 24,
      ceiling: 40,
      text: "18 of 24 calls, ceiling 40",
    })
    expect(budgetOf({})).toBeNull()
    expect(budgetOf(null)).toBeNull()
  })

  it("explains a budget growth step", () => {
    expect(
      budgetStepText({ from: 12, to: 24, ceiling: 40, hypotheses: ["h1"] })
    ).toBe(
      "Budget raised from 12 to 24 calls after H1 moved forward. It stops at the ceiling of 40."
    )
    expect(
      lastBudgetStep([
        {
          at: "",
          attempt: 1,
          phase: "stage",
          tool: "",
          status: "ok",
          message: "",
          duration_ms: 0,
          budget: { from: 12, to: 24, ceiling: 40 },
        },
      ])
    ).toEqual({ from: 12, to: 24, ceiling: 40 })
  })
})

describe("run texts", () => {
  it("writes the meta line", () => {
    expect(
      runMetaText({
        steps: 7,
        running: true,
        cost: "about $0.04",
        window: "Last 1 hour",
      })
    ).toBe("step 7 · about $0.04 so far · Last 1 hour")
    expect(runMetaText({ steps: 12, running: false, took: "22s" })).toBe(
      "12 steps · 22s"
    )
  })

  it("labels evidence and query results", () => {
    expect(evidenceLabel("evidence-3")).toBe("E3")
    expect(evidenceLabel("other")).toBe("other")
    const query = { rows: 0, series: 0, points: 0, empty: true }
    expect(queryResultText(query)).toBe("no data")
    expect(queryResultText({ ...query, empty: false, rows: 11 })).toBe(
      "11 rows"
    )
    expect(
      queryResultText({ ...query, empty: false, series: 2, points: 60 })
    ).toBe("2 series, 60 points")
  })
})
