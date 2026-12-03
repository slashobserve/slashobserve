import { describe, expect, it } from "vitest"

import type { DataPanel, Panel } from "@/spec"

import {
  askAboutEvidence,
  evidenceDataPanel,
  firstQueryText,
  pickedFirst,
  railContentWidth,
  railDiff,
  railDocks,
  railFigureId,
  railRun,
  shownSidebarWidth,
  slotPanel,
} from "./evidence-rail-model"
import {
  evidenceRead,
  ledgerRows,
  liveRunId,
  railTableHeight,
  readCount,
  readMeta,
  sparklineSeries,
} from "./evidence-rail-model"

function read(
  evidenceId: string | undefined,
  rows: number,
  status: "ok" | "error" = "ok"
) {
  return {
    status,
    duration_ms: 182,
    query: {
      rows,
      series: 0,
      points: 0,
      empty: false,
      ...(evidenceId === undefined ? {} : { evidence_id: evidenceId }),
    },
  }
}

describe("evidenceRead and readCount", () => {
  it("takes the last read that became the evidence item, and counts reads", () => {
    const steps = [
      read("evidence-1", 3),
      read(undefined, 1),
      read("evidence-1", 11),
      read("evidence-1", 4, "error"),
      { status: "ok" as const, duration_ms: 5, query: undefined },
    ]
    expect(evidenceRead(steps, "evidence-1")?.query?.rows).toBe(11)
    expect(evidenceRead(steps, "evidence-2")).toBeNull()
    expect(readCount(steps)).toBe(4)
  })
})

describe("readMeta", () => {
  it("says how many table rows show until the person asks for all", () => {
    expect(readMeta(read("evidence-1", 11), true, false)).toEqual({
      text: "5 of 11 rows · 0.2s",
      hiddenRows: 11,
    })
    expect(readMeta(read("evidence-1", 11), true, true)).toEqual({
      text: "11 rows · 0.2s",
      hiddenRows: null,
    })
    expect(readMeta(read("evidence-1", 3), true, false).hiddenRows).toBeNull()
    expect(readMeta(read("evidence-1", 11), false, false).hiddenRows).toBeNull()
  })
})

describe("railTableHeight", () => {
  const sizes = { chrome: 41, header: 32, row: 25 }

  it("fits five rows, all rows when asked, and never more than 25", () => {
    expect(railTableHeight(11, false, sizes)).toBe(41 + 32 + 5 * 25)
    expect(railTableHeight(11, true, sizes)).toBe(41 + 32 + 11 * 25)
    expect(railTableHeight(400, true, sizes)).toBe(41 + 32 + 25 * 25)
  })
})

describe("sparklineSeries", () => {
  it("pairs the first time and number fields, skipping gaps", () => {
    expect(
      sparklineSeries([
        { fields: [{ type: "string", values: ["a"] }] },
        {
          fields: [
            { type: "time", values: [1, 2, 3] },
            { type: "number", values: [5, null, 7] },
          ],
        },
      ])
    ).toEqual([
      [1, 5],
      [3, 7],
    ])
    expect(sparklineSeries([])).toEqual([])
  })
})

describe("ledgerRows", () => {
  const saved = [
    {
      text: "Payments gateway is down",
      status: "confirmed" as const,
      evidence: ["evidence-6"],
      detail: "5xx from the gateway only",
    },
    {
      text: "A deploy broke checkout",
      status: "ruled_out" as const,
      evidence: [],
      detail: null,
    },
  ]

  it("shows the live ledger with its words, struck ruled-out rows and the finding's evidence", () => {
    const rows = ledgerRows(
      {
        focus: "h3",
        hypotheses: [
          { id: "h1", text: "payments gateway is down ", status: "supported" },
          { id: "h2", text: "A deploy broke checkout", status: "ruled_out" },
          {
            id: "h3",
            text: "DNS",
            status: "open",
            next: "read resolver logs",
          },
          { id: "h4", text: "Disk", status: "open" },
        ],
      },
      saved,
      false
    )
    expect(
      rows.map((row) => [row.label, row.word, row.struck, row.evidence])
    ).toEqual([
      ["H1", "Supported", false, ["evidence-6"]],
      ["H2", "Ruled out", true, []],
      ["H3", "Testing", false, []],
      ["H4", "Open", false, []],
    ])
    expect(rows[2]?.next).toBe("read resolver logs")
  })

  it("falls back to the finding's hypotheses when no live ledger reached the reader", () => {
    const rows = ledgerRows(null, saved, true)
    expect(rows.map((row) => [row.word, row.struck, row.lines])).toEqual([
      ["Confirmed", false, ["5xx from the gateway only"]],
      ["Ruled out", true, []],
    ])
  })
})

describe("liveRunId", () => {
  const turn = (
    id: string,
    status: "queued" | "running" | "succeeded" | "failed",
    kind: "build" | "investigate" | undefined = "investigate",
    redacted = false,
    intent: "ask" | "apply" = "apply"
  ) => ({ id, summary: { status, kind, intent, redacted } })

  it("names the last turn while it runs as an investigation or question", () => {
    expect(liveRunId([turn("a", "succeeded"), turn("b", "running")])).toBe("b")
    expect(liveRunId([turn("a", "queued")])).toBe("a")
    expect(liveRunId([turn("a", "running"), turn("b", "succeeded")])).toBeNull()
    expect(liveRunId([turn("a", "running", "build")])).toBeNull()
    expect(liveRunId([turn("a", "running", "build", false, "ask")])).toBe("a")
    expect(liveRunId([turn("a", "running", "investigate", true)])).toBeNull()
    expect(liveRunId([])).toBeNull()
  })
})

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

describe("pickedFirst", () => {
  const items = [{ id: "e1" }, { id: "e2" }, { id: "e3" }]

  it("moves the picked evidence to the top and keeps the rest in order", () => {
    expect(pickedFirst(items, "e2").map((item) => item.id)).toEqual([
      "e2",
      "e1",
      "e3",
    ])
  })

  it("keeps the order when nothing known is picked", () => {
    expect(pickedFirst(items, null)).toBe(items)
    expect(pickedFirst(items, "e9")).toBe(items)
  })
})

describe("railDiff", () => {
  const diffs = [{ requestId: "p1" }, { requestId: "p2" }]

  it("shows the diff of the run the rail was opened for", () => {
    expect(railDiff(diffs, "p1", null)?.requestId).toBe("p1")
    expect(railDiff(diffs, "p1", "a")?.requestId).toBe("p1")
  })

  it("falls back to the shown run's diff, then the latest", () => {
    expect(railDiff(diffs, "a", "p1")?.requestId).toBe("p1")
    expect(railDiff(diffs, null, null)?.requestId).toBe("p2")
    expect(railDiff([], "p1", null)).toBeNull()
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
