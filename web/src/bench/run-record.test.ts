import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"

import {
  budgetOf,
  budgetStepText,
  durationText,
  evidenceLabel,
  evidenceSoFar,
  hypothesisLabel,
  isPartialAnswer,
  lastBudgetStep,
  leadingHypothesis,
  ledgerCountsText,
  queryResultText,
  runKindOf,
  runMetaText,
  runStateOf,
  stageMarks,
  stepTally,
  windowText,
} from "./run-record"

type AgentStep = components["schemas"]["AgentStep"]
type NotChecked = components["schemas"]["FindingNotChecked"]

function step(overrides: Partial<AgentStep> = {}): AgentStep {
  return {
    at: "2026-12-03T10:00:00Z",
    attempt: 1,
    phase: "query",
    tool: "query_range",
    status: "ok",
    message: "",
    duration_ms: 100,
    ...overrides,
  }
}

const rows = {
  datasource_uid: "prom",
  datasource_name: "prom",
  text: "up",
  rows: 0,
  series: 1,
  points: 60,
  empty: false,
}

function notChecked(reason: NotChecked["reason"]): NotChecked {
  return { name: "loki", datasource: "loki", reason, note: null }
}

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
    ).toEqual({ word: "Stopped at the ceiling", tone: "warning" })
    expect(
      runStateOf({ ...failed, failure_code: "model_call_limit" }, "Ask").word
    ).toBe("Stopped at the limit")
    expect(
      runStateOf({ ...failed, failure_code: "daily_spend_limit" }, "Ask").word
    ).toBe("Not started")
    expect(
      runStateOf({ ...failed, failure_code: "canceled" }, "Ask").word
    ).toBe("Stopped")
    expect(
      runStateOf({ ...failed, failure_code: "provider_error" }, "Ask").tone
    ).toBe("critical")
    expect(runStateOf({ ...ended, failure_code: null }, "Revise").word).toBe(
      "Proposal ready"
    )
  })

  it("calls an answer that left a source out partial", () => {
    const ended = {
      status: "succeeded" as const,
      state: "succeeded" as const,
      failure_code: null,
    }
    expect(
      runStateOf(ended, "Ask", { not_checked: [notChecked("unreachable")] })
    ).toEqual({ word: "Partial answer", tone: "warning" })
    expect(
      runStateOf(ended, "Ask", { not_checked: [notChecked("no_match")] }).word
    ).toBe("Answered")
  })
})

describe("isPartialAnswer", () => {
  it("counts only sources the answer could not read", () => {
    expect(isPartialAnswer(null)).toBe(false)
    expect(isPartialAnswer({})).toBe(false)
    for (const reason of ["unreachable", "no_access", "timed_out"] as const) {
      expect(isPartialAnswer({ not_checked: [notChecked(reason)] })).toBe(true)
    }
    for (const reason of [
      "no_match",
      "out_of_scope",
      "not_a_source",
    ] as const) {
      expect(isPartialAnswer({ not_checked: [notChecked(reason)] })).toBe(false)
    }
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
      calls: "18 of 24 calls",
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
  it("writes how long a step took in seconds", () => {
    expect(durationText(400)).toBe("0.4s")
    expect(durationText(3200)).toBe("3.2s")
    expect(durationText(30000)).toBe("30.0s")
    expect(durationText(10)).toBe("<0.1s")
  })

  it("writes the meta line", () => {
    expect(
      runMetaText({
        steps: 7,
        running: true,
        cost: "about $0.04",
        window: "Last 1 hour",
      })
    ).toBe("step 8 · about $0.04 so far · Last 1 hour")
    expect(runMetaText({ steps: 12, running: false, took: "22s" })).toBe(
      "12 steps · 22s"
    )
    expect(runMetaText({ steps: 1, running: false })).toBe("1 step")
    expect(
      runMetaText({ steps: 0, running: false, took: "1s", cost: "$0" })
    ).toBe("0 steps")
    expect(runMetaText({ steps: null, running: true, took: "4s" })).toBe("4s")
  })

  it("writes the window with times only for today", () => {
    const utc = { time_zone: "UTC" }
    const now = new Date("2026-12-03T22:00:00Z")
    const window = {
      from: "2026-12-03T20:19:00Z",
      to: "2026-12-03T21:19:00Z",
      as_of: null,
      scope: utc,
    }
    expect(windowText(window, now)).toBe("20:19 to 21:19 UTC")
    expect(
      windowText(
        { ...window, from: "2026-12-02T20:19:00Z", to: "2026-12-02T21:19:00Z" },
        now
      )
    ).toBe("2 Dec 20:19 to 21:19 UTC")
    expect(windowText({ ...window, from: "2026-12-02T23:30:00Z" }, now)).toBe(
      "2 Dec 23:30 to 3 Dec 21:19 UTC"
    )
    expect(
      windowText(
        { ...window, from: "2025-12-02T20:19:00Z", to: "2025-12-02T21:19:00Z" },
        now
      )
    ).toBe("2 Dec 2025 20:19 to 21:19 UTC")
    expect(windowText({ ...window, as_of: "2026-11-14T09:00:00Z" }, now)).toBe(
      "as of 14 Nov 09:00"
    )
    expect(windowText({ ...window, from: null }, now)).toBeNull()
  })

  it("tallies the steps for the ticks", () => {
    const steps = [
      step({ query: rows }),
      step({ query: { ...rows, empty: true, series: 0, points: 0 } }),
      step({ status: "error", code: "query_timeout" }),
      step({ phase: "ledger", tool: "note_hypotheses" }),
    ]
    expect(stepTally(steps, true, "H1")).toEqual({
      ticks: ["done", "empty", "failed", "done", "current"],
      text: "3 done · 1 failed · testing H1 · 1 returned no rows",
    })
    expect(stepTally(steps.slice(0, 1), true, null).text).toBe(
      "1 done · 1 running"
    )
    expect(stepTally(steps.slice(0, 1), false, null)).toEqual({
      ticks: ["done"],
      text: "1 done",
    })
    expect(evidenceSoFar(steps)).toBe(1)
  })

  it("names the leading hypothesis and counts the ledger", () => {
    const hypotheses = [
      { id: "a", text: "The gateway fails", status: "open" as const },
      { id: "b", text: "A deploy broke it", status: "ruled_out" as const },
      { id: "c", text: "The cache is cold", status: "open" as const },
    ]
    expect(leadingHypothesis({ hypotheses, focus: "c" })).toEqual({
      label: "H3",
      text: "The cache is cold",
    })
    expect(leadingHypothesis({ hypotheses })).toEqual({
      label: "H1",
      text: "The gateway fails",
    })
    expect(leadingHypothesis(null)).toBeNull()
    expect(ledgerCountsText({ hypotheses, focus: "a" }, false)).toEqual([
      "1 testing",
      "1 open",
      "1 ruled out",
    ])
    expect(hypothesisLabel(hypotheses, "b")).toBe("H2")
    expect(hypothesisLabel(hypotheses, undefined)).toBeNull()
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
