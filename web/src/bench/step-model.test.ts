import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"

import {
  narrowerWindow,
  sameWindow,
  stepProblem,
  stepTitle,
  widerWindow,
} from "./step-model"

type AgentStep = components["schemas"]["AgentStep"]
type NotChecked = components["schemas"]["FindingNotChecked"]

const query = {
  datasource_uid: "prom",
  datasource_name: "prom",
  text: "up",
  rows: 0,
  series: 1,
  points: 60,
  empty: false,
}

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

function notChecked(reason: NotChecked["reason"], name: string): NotChecked {
  return { name, datasource: name, datasource_name: name, reason, note: null }
}

describe("stepTitle", () => {
  it("names the read by its datasource type", () => {
    expect(stepTitle(step({ query }), "prometheus", "Checkout 5xx")).toEqual({
      action: "query Prometheus",
      label: "Checkout 5xx",
    })
    expect(stepTitle(step({ query }), "loki", null)).toEqual({
      action: "search Loki",
      label: null,
    })
    expect(stepTitle(step({ query }), "unknown", null).action).toBe("query")
  })

  it("keeps the tool name when there is no read", () => {
    expect(stepTitle(step({ status: "error" }), "prometheus", null)).toEqual({
      action: "query",
      label: null,
    })
    expect(
      stepTitle(step({ tool: "list_datasources" }), undefined, null).action
    ).toBe("list datasources")
    expect(
      stepTitle(
        step({ phase: "ledger", tool: "note_hypotheses", message: "H2 out" }),
        undefined,
        "ignored"
      )
    ).toEqual({ action: "note hypotheses", label: "H2 out" })
  })
})

describe("stepProblem", () => {
  it("says nothing about a step that returned data", () => {
    expect(stepProblem(step({ query }), [])).toBeNull()
  })

  it("calls an empty read a result and offers a wider window", () => {
    expect(stepProblem(step({ query: { ...query, empty: true } }), [])).toEqual(
      {
        tone: "empty",
        text: "Nothing matched in this window. That is a result, not an error.",
        action: { kind: "widen" },
      }
    )
  })

  it("names an unreachable datasource only when the answer names one", () => {
    const failed = step({ status: "error", code: "datasource_unavailable" })
    expect(
      stepProblem(failed, [notChecked("unreachable", "loki")])
    ).toMatchObject({
      text: "loki is unreachable, so this answer leaves it out.",
      action: { kind: "retry", label: "Retry with loki" },
    })
    expect(
      stepProblem(failed, [
        notChecked("unreachable", "loki"),
        notChecked("unreachable", "tempo"),
      ])
    ).toMatchObject({
      text: "The datasource is unreachable, so this answer leaves it out.",
      action: { kind: "retry", label: "Try again" },
    })
  })

  it("offers a narrower window after a timeout", () => {
    expect(
      stepProblem(
        step({ status: "error", code: "query_timeout", duration_ms: 30_000 }),
        []
      )
    ).toEqual({
      tone: "timeout",
      text: "Timed out after 30 s.",
      action: { kind: "narrow" },
    })
  })

  it("offers nothing for a datasource the requester cannot read", () => {
    expect(
      stepProblem(step({ status: "error", code: "admins_only_datasource" }), [
        notChecked("no_access", "payments"),
      ])
    ).toEqual({
      tone: "no-access",
      text: "You cannot read payments (Admins only). Answered without it.",
      action: null,
    })
  })

  it("reads a member's unknown datasource as one they cannot read", () => {
    expect(
      stepProblem(
        step({ status: "error", code: "unknown_datasource", message: "x" }),
        [notChecked("no_access", "payments")]
      )
    ).toEqual({
      tone: "no-access",
      text: "You cannot read payments (Admins only). Answered without it.",
      action: null,
    })
    expect(
      stepProblem(
        step({ status: "error", code: "unknown_datasource", message: "x" }),
        [notChecked("no_access", "payments"), notChecked("no_access", "ledger")]
      )
    ).toMatchObject({ tone: "failed", text: "x" })
    expect(
      stepProblem(
        step({ status: "error", code: "unknown_datasource", message: "x" }),
        []
      )
    ).toMatchObject({ tone: "failed", text: "x" })
  })

  it("falls back to the step's message", () => {
    expect(
      stepProblem(step({ status: "error", message: "bad query" }), [])
    ).toMatchObject({ tone: "failed", text: "bad query", action: null })
    expect(stepProblem(step({ status: "error" }), [])?.text).toBe(
      "This step failed."
    )
  })
})

describe("re-run windows", () => {
  const end = Date.parse("2026-12-03T21:00:00Z")
  const hour = {
    from: new Date(end - 3_600_000).toISOString(),
    to: new Date(end).toISOString(),
  }

  it("asks the same window again", () => {
    expect(
      sameWindow({ ...hour, scope: { from: "now-1h", to: "now" } })
    ).toEqual({ label: "", from: "now-1h", to: "now" })
    expect(sameWindow(hour)).toEqual({
      label: "",
      from: String(end - 3_600_000),
      to: String(end),
    })
    expect(sameWindow({ from: null, to: null })).toBeNull()
  })

  it("steps to the next shorter or longer preset", () => {
    const relative = { ...hour, scope: { from: "now-1h", to: "now" } }
    expect(narrowerWindow(relative)).toEqual({
      label: "15m",
      from: "now-15m",
      to: "now",
    })
    expect(widerWindow(relative)).toEqual({
      label: "6h",
      from: "now-6h",
      to: "now",
    })
    expect(widerWindow(hour)).toEqual({
      label: "6h",
      from: String(end - 6 * 3_600_000),
      to: String(end),
    })
  })

  it("stops at the shortest and longest presets", () => {
    const short = {
      from: new Date(end - 15 * 60_000).toISOString(),
      to: hour.to,
    }
    expect(narrowerWindow(short)).toBeNull()
    const long = {
      from: new Date(end - 7 * 24 * 3_600_000).toISOString(),
      to: hour.to,
    }
    expect(widerWindow(long)).toBeNull()
  })
})
