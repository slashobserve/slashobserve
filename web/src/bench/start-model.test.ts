import { describe, expect, it } from "vitest"

import {
  liveSignalWindow,
  movePrompts,
  moveText,
  suggestionStart,
} from "./start-model"

describe("start page signals", () => {
  it("reads signals only for a live window the server takes", () => {
    expect(liveSignalWindow({ from: "now-1h", to: "now", asOf: null })).toBe(
      "1h"
    )
    expect(liveSignalWindow({ from: "now-24h", to: "now", asOf: null })).toBe(
      "24h"
    )
    expect(
      liveSignalWindow({
        from: "now-1h",
        to: "now",
        asOf: "2026-11-14T09:00:00Z",
      })
    ).toBeNull()
    expect(
      liveSignalWindow({ from: "now-7d", to: "now", asOf: null })
    ).toBeNull()
    expect(
      liveSignalWindow({ from: "now-2m", to: "now", asOf: null })
    ).toBeNull()
    expect(
      liveSignalWindow({
        from: "2026-11-14T08:00:00Z",
        to: "2026-11-14T09:00:00Z",
        asOf: null,
      })
    ).toBeNull()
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
})
