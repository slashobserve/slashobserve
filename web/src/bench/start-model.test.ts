import { describe, expect, it } from "vitest"

import {
  benchKind,
  benchState,
  benchWindow,
  changedCaption,
  followUpQuestions,
  movePrompts,
  moveSpark,
  moveTone,
  scopePlaceholder,
  signalReadOf,
  suggestedCaption,
  suggestionStart,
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
    expect(suggestedCaption(draft)).toBe(
      "Built from the services and signals it found"
    )
    expect(suggestedCaption(replay)).toBe(
      "Built from what the data held as of 14 Nov 09:00 UTC"
    )
    expect(changedCaption(replay, ["prom"], 300)).toBe(
      "The biggest moves in the 1h before 14 Nov 09:00 UTC, against the hour before. Read from prom."
    )
  })

  it("words a move and the questions it starts", () => {
    const move = {
      service: "payments",
      label: "errors per minute",
      change: "up 6x",
      since: "2026-11-14T20:41:00Z",
    } as const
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

  it("keeps only questions for a follow-up", () => {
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

  it("says what the moves compare and where they were read", () => {
    expect(changedCaption(draft, ["prom", "ch"], 300)).toBe(
      "The biggest moves in the last 1h, against the hour before. Read from prom and ch every 5 minutes."
    )
    expect(changedCaption({ ...draft, from: "now-30m" }, [], 60)).toBe(
      "The biggest moves in the last 30m, against the 30 minutes before."
    )
    expect(
      changedCaption({ ...draft, from: "now-6h" }, ["a", "b", "c"], 60)
    ).toBe(
      "The biggest moves in the last 6h, against the 6 hours before. Read from a, b and c every minute."
    )
  })

  it("marks a move by whether it is bad news", () => {
    expect(moveTone({ measure: "errors_per_minute", direction: "up" })).toBe(
      "critical"
    )
    expect(moveTone({ measure: "errors_per_minute", direction: "down" })).toBe(
      "none"
    )
    expect(moveTone({ measure: "p95_latency_ms", direction: "up" })).toBe(
      "warning"
    )
    expect(
      moveTone({ measure: "requests_per_second", direction: "down" })
    ).toBe("warning")
    expect(moveTone({ measure: "requests_per_second", direction: "up" })).toBe(
      "none"
    )
  })

  it("words the box from the scope", () => {
    const three = { ...draft, services: ["checkout", "payments", "frontend"] }
    expect(scopePlaceholder(three, false)).toBe(
      "Ask about checkout, payments and frontend in the last 1h"
    )
    expect(scopePlaceholder(three, true)).toBe("Ask about the last 1h")
    expect(
      scopePlaceholder(
        { ...three, services: [...three.services, "cart"] },
        false
      )
    ).toBe("Ask about checkout, payments, frontend and 1 more in the last 1h")
    expect(scopePlaceholder({ ...draft, services: [] }, false)).toBe(
      "Ask about the last 1h"
    )
    expect(
      scopePlaceholder({ ...draft, asOf: "1763110800000", services: [] }, false)
    ).toBe("Ask about the last 1h as of 14 Nov 09:00 UTC")
    expect(
      scopePlaceholder(
        { ...draft, from: "1763107200000", to: "1763110800000" },
        false
      )
    ).toBe("Ask about checkout in this window")
  })
})

describe("recent chats", () => {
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

describe("moveSpark", () => {
  const points = [
    { at: "2026-11-14T20:00:00Z", value: 1 },
    { at: "2026-11-14T20:30:00Z", value: 2 },
    { at: "2026-11-14T21:00:00Z", value: 12 },
  ]

  it("draws the points and places the start of the rise", () => {
    expect(moveSpark({ points, since: "2026-11-14T20:15:00Z" })).toEqual({
      points: [
        [Date.parse("2026-11-14T20:00:00Z"), 1],
        [Date.parse("2026-11-14T20:30:00Z"), 2],
        [Date.parse("2026-11-14T21:00:00Z"), 12],
      ],
      since: 0.25,
    })
  })

  it("leaves out a start outside the points", () => {
    expect(
      moveSpark({ points, since: "2026-11-14T19:00:00Z" })?.since
    ).toBeNull()
    expect(moveSpark({ points })?.since).toBeNull()
  })

  it("draws nothing without two points in time", () => {
    expect(moveSpark({})).toBeNull()
    expect(moveSpark({ points: [] })).toBeNull()
    expect(moveSpark({ points: points.slice(0, 1) })).toBeNull()
  })
})
