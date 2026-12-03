import { describe, expect, it } from "vitest"

import {
  benchKind,
  benchState,
  benchWindow,
  changedHeading,
  followUpQuestions,
  movePrompts,
  moveText,
  signalReadOf,
  suggestedCaption,
  suggestionStart,
  suggestionWord,
} from "./start-model"

describe("start page signals", () => {
  const draft = {
    from: "now-1h",
    to: "now",
    timeZone: "UTC",
    asOf: null,
    datasourceUids: ["prom"],
    services: ["checkout"],
  }

  it("reads signals only for a window the server takes", () => {
    expect(signalReadOf(draft, false)).toEqual({
      window: "1h",
      services: ["checkout"],
      datasources: ["prom"],
      tz: "UTC",
    })
    expect(signalReadOf({ ...draft, from: "now-24h" }, false)?.window).toBe(
      "24h"
    )
    expect(signalReadOf({ ...draft, from: "now-7d" }, false)).toBeNull()
    expect(signalReadOf({ ...draft, from: "now-2m" }, false)).toBeNull()
    expect(
      signalReadOf(
        { ...draft, from: "2026-11-14T08:00:00Z", to: "2026-11-14T09:00:00Z" },
        false
      )
    ).toBeNull()
  })

  it("replays the reads as of the scope's time for an Admin only", () => {
    const replay = { ...draft, asOf: "1763110800000" }
    expect(signalReadOf(replay, true)?.asOf).toBe("1763110800000")
    expect(signalReadOf(replay, false)).toBeNull()
    expect(suggestedCaption(draft)).toBeNull()
    expect(suggestedCaption(replay)).toBe("Suggested as of 14 Nov 09:00 UTC")
    expect(changedHeading(draft)).toBe(
      "What changed · Last 1 hour against the window before"
    )
    expect(changedHeading(replay)).toBe(
      "What changed · Last 1 hour as of 14 Nov 09:00 UTC against the window before"
    )
  })

  it("words a move and the questions it starts", () => {
    const move = {
      service: "payments",
      label: "errors per minute",
      change: "up 6x",
      since: "2026-11-14T20:41:00Z",
    } as const
    expect(moveText(move)).toBe("errors per minute up 6x")
    expect(movePrompts(move, "UTC")).toEqual({
      investigate: "Why is payments errors per minute up 6x since 20:41?",
      ask: "How did payments errors per minute change against the window before?",
    })
    expect(
      movePrompts(
        { service: "cart", label: "p95 latency", change: "new" },
        "UTC"
      ).investigate
    ).toBe("Why did cart start reporting p95 latency?")
  })

  it("starts each suggestion as its kind", () => {
    expect(
      suggestionStart({ kind: "investigate", text: "Why?", basis: "changed" })
    ).toEqual({ kind: "investigate", prompt: "Why?" })
    expect(
      suggestionStart({
        kind: "revise",
        text: "Add a panel",
        basis: "changed",
        dashboard: { id: "d1", title: "Checkout" },
      })
    ).toEqual({ kind: "revise", prompt: "Add a panel", dashboardId: "d1" })
    expect(
      suggestionStart({ kind: "revise", text: "Add a panel", basis: "start" })
    ).toEqual({ kind: "ask", prompt: "Add a panel" })
  })

  it("says each kind and keeps only questions for a follow-up", () => {
    expect(suggestionWord({ kind: "ask" })).toBeNull()
    expect(suggestionWord({ kind: "investigate" })).toBe("Investigate")
    expect(suggestionWord({ kind: "revise" })).toBe("Change")
    expect(
      followUpQuestions([
        { kind: "investigate", text: "Why did payment errors rise?" },
        { kind: "ask", text: "Which checkout routes are slowest right now?" },
        { kind: "revise", text: "Add a panel" },
      ])
    ).toEqual([
      {
        label: "Which checkout routes are slowest right now?",
        prompt: "Which checkout routes are slowest right now?",
      },
    ])
  })
})

describe("recent benches", () => {
  const now = Date.parse("2026-11-14T21:00:00Z")
  const live = {
    from: "now-1h",
    to: "now",
    time_zone: "UTC",
    as_of: null,
  }

  it("says the window, with when it ends unless it ends now", () => {
    expect(benchWindow(null, now)).toBeNull()
    expect(benchWindow(live, now)).toBe("1h")
    expect(benchWindow({ ...live, from: "now-24h" }, now)).toBe("24h")
    expect(benchWindow({ ...live, as_of: "2026-11-14T19:02:00Z" }, now)).toBe(
      "1h · 19:02"
    )
    expect(benchWindow({ ...live, as_of: "2026-11-12T19:02:00Z" }, now)).toBe(
      "1h · 12 Nov 19:02"
    )
    expect(
      benchWindow(
        {
          ...live,
          from: String(Date.parse("2026-11-14T13:00:00Z")),
          to: String(Date.parse("2026-11-14T19:00:00Z")),
          time_zone: "Asia/Kolkata",
        },
        now
      )
    ).toBe("6h · 00:30")
  })

  it("names the kind and the state of a bench", () => {
    expect(
      benchKind({ dashboard_id: null, last_turn: { investigation: true } })
    ).toBe("investigate")
    expect(benchKind({ dashboard_id: "d1", last_turn: null })).toBe("dashboard")
    expect(benchKind({ dashboard_id: null, last_turn: null })).toBe("ask")
    expect(benchState("succeeded").word).toBe("Answered")
    expect(benchState("canceling").word).toBe("Running")
    expect(benchState("failed").word).toBe("Stopped")
  })
})
