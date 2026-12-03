import { describe, expect, it } from "vitest"

import type { DataPanel, Panel } from "@/spec"

import {
  askAboutEvidence,
  evidenceDataPanel,
  firstQueryText,
  railContentWidth,
  railDocks,
  railFigureId,
  railRun,
  shownSidebarWidth,
  slotPanel,
} from "./evidence-rail-model"

const panel: DataPanel = {
  id: "evidence-1",
  type: "timeseries",
  title: "Checkout 5xx per minute",
  datasource: "prom",
  gridPos: { x: 12, y: 4, w: 12, h: 8 },
  queries: [
    { query: "up", hide: true },
    { query: 'sum(rate(http_server_requests_total{code=~"5.."}[1m]))' },
  ],
}

const text: Panel = {
  id: "evidence-2",
  type: "text",
  title: "Note",
  gridPos: { x: 0, y: 0, w: 24, h: 4 },
  content: "hello",
}

describe("railDocks", () => {
  it("docks only when the chat keeps its reading column beside the rail", () => {
    expect(railContentWidth).toBe(1192)
    expect(railDocks(1440, 248)).toBe(true)
    expect(railDocks(1439, 248)).toBe(false)
    expect(railDocks(1280, 52)).toBe(true)
    expect(railDocks(1200, 52)).toBe(false)
    expect(railDocks(390, 0)).toBe(false)
  })

  it("counts a collapsed or folded sidebar at its rail width", () => {
    expect(
      shownSidebarWidth({ width: 300, collapsed: false, folded: false })
    ).toBe(300)
    expect(
      shownSidebarWidth({ width: 300, collapsed: true, folded: false })
    ).toBe(52)
    expect(
      shownSidebarWidth({ width: 300, collapsed: false, folded: true })
    ).toBe(52)
  })
})

describe("railRun", () => {
  const runs = [
    { id: "a", evidence: 2 },
    { id: "b", evidence: 0 },
    { id: "c", evidence: 1 },
  ]

  it("shows the picked run when it has evidence", () => {
    expect(railRun(runs, "a")?.id).toBe("a")
  })

  it("falls back to the latest run with evidence", () => {
    expect(railRun(runs, null)?.id).toBe("c")
    expect(railRun(runs, "b")?.id).toBe("c")
    expect(railRun(runs, "gone")?.id).toBe("c")
  })

  it("is empty when no run has evidence", () => {
    expect(railRun([{ id: "b", evidence: 0 }], null)).toBeNull()
  })
})

describe("evidence panels", () => {
  it("copies the first visible query", () => {
    expect(firstQueryText(panel)).toBe(
      'sum(rate(http_server_requests_total{code=~"5.."}[1m]))'
    )
    expect(firstQueryText(text)).toBeNull()
  })

  it("finds only data panels", () => {
    expect(evidenceDataPanel([panel, text], "evidence-1")?.id).toBe(
      "evidence-1"
    )
    expect(evidenceDataPanel([panel, text], "evidence-2")).toBeNull()
    expect(evidenceDataPanel([panel], "evidence-9")).toBeNull()
  })

  it("places a pinned panel full width at the slot, keeping its height", () => {
    const placed = slotPanel(panel, { id: "evidence", y: 30, title: "5xx" })
    expect(placed.id).toBe("evidence")
    expect(placed.title).toBe("5xx")
    expect(placed.gridPos).toEqual({ x: 0, y: 30, w: 24, h: 8 })
    expect(placed.queries).toBe(panel.queries)
  })

  it("names rail figures apart from inline ones", () => {
    expect(railFigureId("r1", "evidence-1")).toBe("rail-run-r1-evidence-1")
  })
})

describe("askAboutEvidence", () => {
  const item = {
    label: "E1",
    title: "Checkout 5xx per minute",
    from: "2026-12-02T20:19:00Z",
    to: "2026-12-02T21:19:00Z",
  }

  it("names the evidence, its window and query before the question", () => {
    expect(
      askAboutEvidence(item, "sum(rate(x[1m]))", "  Why the step at 20:41? ")
    ).toBe(
      'About evidence E1 "Checkout 5xx per minute" of your answer above (2026-12-02T20:19:00Z to 2026-12-02T21:19:00Z, query: sum(rate(x[1m]))):\nWhy the step at 20:41?'
    )
    expect(askAboutEvidence(item, null, "Why?")).toBe(
      'About evidence E1 "Checkout 5xx per minute" of your answer above (2026-12-02T20:19:00Z to 2026-12-02T21:19:00Z):\nWhy?'
    )
  })

  it("cuts a long query so the prompt stays under its limit", () => {
    const prompt = askAboutEvidence(item, "x".repeat(5000), "Why?")
    expect(prompt).toContain(`${"x".repeat(999)}…`)
    expect(prompt.length).toBeLessThan(1200)
  })
})
