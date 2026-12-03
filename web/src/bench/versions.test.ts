import { describe, expect, it } from "vitest"

import type { Panel } from "@/spec"

import {
  clockRange,
  compareClaims,
  dayWord,
  figureParts,
  foldsIntoNewer,
  movedCountText,
  newerVersion,
  newestWindowFirst,
  niceCeiling,
  overlayPoints,
  sameWindowDayBefore,
  sharedRead,
  versionLabel,
  versionText,
} from "./versions"

const now = new Date("2026-12-03T15:49:00Z")

type Figure = { quantity: string | null; value: number; unit?: string }

function claim(text: string, ...figures: Figure[]) {
  return {
    text,
    figures: figures.map((figure) => ({
      text: `${figure.value}${figure.unit ?? ""}`,
      value: figure.value,
      unit: figure.unit ?? null,
      quantity: figure.quantity,
    })),
    evidence: [],
    inferred: false,
  }
}

function texts(rows: ReturnType<typeof compareClaims>) {
  return rows.map((row) => [
    row.left?.text ?? null,
    row.right?.text ?? null,
    row.moved,
  ])
}

describe("version names", () => {
  it("names the day of the window a version read", () => {
    expect(dayWord("2026-12-03T10:00:00Z", now, "UTC")).toBe("Today")
    expect(dayWord("2026-12-02T10:00:00Z", now, "UTC")).toBe("Yesterday")
    expect(dayWord("2026-11-14T10:00:00Z", now, "UTC")).toBe("14 Nov")
    const yesterday = {
      from: "2026-12-02T14:49:00Z",
      to: "2026-12-02T15:49:00Z",
      as_of: null,
      created_at: "2026-12-03T15:50:00Z",
    }
    expect(versionLabel(yesterday, now, "UTC")).toBe("15:49 yesterday")
    expect(versionText(yesterday, now, "UTC")).toBe(
      "Yesterday · 14:49 to 15:49 UTC"
    )
    expect(
      versionLabel(
        { ...yesterday, from: null, to: null, created_at: "2026-11-14T09:00Z" },
        now,
        "UTC"
      )
    ).toBe("14 Nov 09:00")
    expect(
      versionText(
        {
          from: null,
          to: null,
          as_of: "2026-11-14T09:00:00Z",
          created_at: "2026-12-03T15:00:00Z",
        },
        now,
        "UTC"
      )
    ).toBe("Today · no window, replayed")
  })

  it("dates the start of a window that crosses midnight", () => {
    expect(
      clockRange("2026-12-02T23:30:00Z", "2026-12-03T00:30:00Z", "UTC")
    ).toBe("2 Dec 23:30 to 00:30 UTC")
  })

  it("puts the newest window first, whenever it ran", () => {
    const today = {
      id: "a",
      from: "2026-12-03T14:49:00Z",
      to: "2026-12-03T15:49:00Z",
      as_of: null,
      created_at: "2026-12-03T15:49:00Z",
    }
    const dayBefore = {
      ...today,
      id: "b",
      from: "2026-12-02T14:49:00Z",
      to: "2026-12-02T15:49:00Z",
      created_at: "2026-12-03T15:55:00Z",
    }
    expect(newestWindowFirst([dayBefore, today]).map((v) => v.id)).toEqual([
      "a",
      "b",
    ])
  })
})

describe("compareClaims", () => {
  it("pairs claims by the figure they measure and marks the ones that moved", () => {
    const rows = compareClaims(
      [
        claim("Checkout 5xx 37/min", { quantity: "checkout 5xx", value: 37 }),
        claim("process_order errors 243", { quantity: "errors", value: 243 }),
        claim("Card declines 440, steady", {
          quantity: "Card  declines",
          value: 440,
        }),
      ],
      [
        claim("Checkout 5xx 10/min", { quantity: "checkout 5xx", value: 10 }),
        claim("process_order errors 243", { quantity: "errors", value: 243 }),
        claim("Card declines 452", { quantity: "card declines", value: 452 }),
      ]
    )
    expect(rows.map((row) => row.moved)).toEqual([true, false, false])
    expect(movedCountText(rows)).toBe("1 claim's numbers moved.")
    expect(movedCountText([])).toBe("No claim's numbers moved.")
  })

  it("lines up reordered claims", () => {
    const rows = compareClaims(
      [
        claim("A 1", { quantity: "a", value: 1 }),
        claim("B 2", { quantity: "b", value: 2 }),
      ],
      [
        claim("B 2", { quantity: "b", value: 2 }),
        claim("A 5", { quantity: "a", value: 5 }),
      ]
    )
    expect(texts(rows)).toEqual([
      ["A 1", "A 5", true],
      ["B 2", "B 2", false],
    ])
  })

  it("gives an added claim its own row without moving the others", () => {
    const rows = compareClaims(
      [
        claim("5xx 37", { quantity: "5xx", value: 37 }),
        claim("Gateway down 74", { quantity: "gateway", value: 74 }),
        claim("Declines 440", { quantity: "declines", value: 440 }),
      ],
      [
        claim("5xx 37", { quantity: "5xx", value: 37 }),
        claim("Declines 440", { quantity: "declines", value: 440 }),
      ]
    )
    expect(texts(rows)).toEqual([
      ["5xx 37", "5xx 37", false],
      ["Gateway down 74", null, false],
      ["Declines 440", "Declines 440", false],
    ])
  })

  it("keeps a dropped claim where it stood", () => {
    const rows = compareClaims(
      [
        claim("5xx 37", { quantity: "5xx", value: 37 }),
        claim("Declines 440", { quantity: "declines", value: 440 }),
      ],
      [
        claim("Deploy at 20:41"),
        claim("5xx 10", { quantity: "5xx", value: 10 }),
        claim("Gateway fine 0", { quantity: "gateway", value: 0 }),
        claim("Declines 440", { quantity: "declines", value: 440 }),
      ]
    )
    expect(texts(rows)).toEqual([
      [null, "Deploy at 20:41", false],
      ["5xx 37", "5xx 10", true],
      [null, "Gateway fine 0", false],
      ["Declines 440", "Declines 440", false],
    ])
  })

  it("pairs claims with no named figure by their text", () => {
    const rows = compareClaims(
      [claim("Frontend errors repeat checkout."), claim("New idea")],
      [claim("frontend errors  repeat checkout.")]
    )
    expect(texts(rows)).toEqual([
      [
        "Frontend errors repeat checkout.",
        "frontend errors  repeat checkout.",
        false,
      ],
      ["New idea", null, false],
    ])
  })

  it("counts a figure as moved only when it changed by a fifth or more", () => {
    const rows = compareClaims(
      [
        claim("errors 243", { quantity: "errors", value: 243 }),
        claim("gateway 74", { quantity: "gateway", value: 74 }),
        claim("p95 0", { quantity: "p95", value: 0 }),
      ],
      [
        claim("errors 231", { quantity: "errors", value: 231 }),
        claim("gateway 0", { quantity: "gateway", value: 0 }),
        claim("p95 0", { quantity: "p95", value: 0 }),
      ]
    )
    expect(rows.map((row) => row.moved)).toEqual([false, true, false])
  })

  it("compares units as well as values", () => {
    const rows = compareClaims(
      [claim("p95 2s", { quantity: "p95", value: 2, unit: "s" })],
      [claim("p95 2ms", { quantity: "p95", value: 2, unit: "ms" })]
    )
    expect(rows[0]?.moved).toBe(true)
  })
})

describe("figureParts", () => {
  it("marks each figure where the text writes it", () => {
    expect(
      figureParts("Checkout 5xx 37/min after 20:41", [{ text: "37/min" }])
    ).toEqual([
      { text: "Checkout 5xx ", figure: false },
      { text: "37/min", figure: true },
      { text: " after 20:41", figure: false },
    ])
    expect(figureParts("no numbers", [{ text: "12" }])).toEqual([
      { text: "no numbers", figure: false },
    ])
  })
})

function series(
  id: string,
  query: string,
  type: "timeseries" | "table" = "timeseries"
): Panel {
  return {
    id,
    type,
    title: id,
    gridPos: { x: 0, y: 0, w: 12, h: 8 },
    datasource: "prom",
    queries: [{ query }],
  }
}

describe("sharedRead", () => {
  it("finds the evidence both versions read the same way", () => {
    const left = [series("evidence-1", "sum(rate(x[1m]))")]
    const right = [
      series("evidence-1", "up"),
      series("evidence-2", "sum(rate(x[1m]))  "),
    ]
    expect(sharedRead(left, right)?.right.id).toBe("evidence-2")
    expect(sharedRead(left, [series("evidence-1", "up")])).toBeNull()
    expect(
      sharedRead(
        [series("evidence-1", "q", "table")],
        [series("evidence-1", "q", "table")]
      )
    ).toBeNull()
  })
})

describe("overlayPoints", () => {
  const meta = {
    kind: "range" as const,
    from: "2026-12-02T14:49:00Z",
    to: "2026-12-02T15:49:00Z",
    step_ms: 60_000,
    queries: [],
    cached: false,
    executed_at: "2026-12-03T15:49:00Z",
    truncated: false,
    partial: false,
    rows: 0,
  }
  const start = Date.parse(meta.from)

  it("reads one series as offsets from the start of its window", () => {
    expect(
      overlayPoints({
        frames: [
          {
            ref: "A",
            fields: [
              {
                name: "Time",
                type: "time",
                values: [start, start + 60_000, start + 120_000],
              },
              { name: "Value", type: "number", values: [3, null, 5] },
            ],
          },
        ],
        meta,
      })
    ).toEqual([
      { offset: 0, value: 3 },
      { offset: 120_000, value: 5 },
    ])
  })

  it("draws nothing for several series", () => {
    const frame = {
      ref: "A",
      fields: [
        { name: "Time", type: "time" as const, values: [start] },
        { name: "Value", type: "number" as const, values: [1] },
      ],
    }
    expect(overlayPoints({ frames: [frame, frame], meta })).toBeNull()
  })
})

describe("niceCeiling", () => {
  it("rounds the top of the axis up to a round number", () => {
    expect(niceCeiling(41)).toBe(50)
    expect(niceCeiling(0.18)).toBe(0.2)
    expect(niceCeiling(0)).toBe(1)
  })
})

describe("sameWindowDayBefore", () => {
  it("moves a resolved window back one day", () => {
    expect(
      sameWindowDayBefore({
        from: "2026-12-03T14:49:00Z",
        to: "2026-12-03T15:49:00Z",
      })
    ).toEqual({
      from: String(Date.parse("2026-12-02T14:49:00Z")),
      to: String(Date.parse("2026-12-02T15:49:00Z")),
    })
    expect(sameWindowDayBefore({ from: null, to: null })).toBeNull()
  })
})

describe("folding older versions", () => {
  const versions = [
    { id: "a", state: "succeeded" as const },
    { id: "b", state: "running" as const },
  ]

  it("names the newer run only for an older version of the question", () => {
    expect(newerVersion("a", versions)).toEqual(versions[1])
    expect(newerVersion("b", versions)).toBeNull()
    expect(newerVersion("c", versions)).toBeNull()
    expect(newerVersion("a", undefined)).toBeNull()
  })

  it("folds once the newer run has settled", () => {
    expect(foldsIntoNewer("running")).toBe(false)
    expect(foldsIntoNewer("queued")).toBe(false)
    expect(foldsIntoNewer("canceling")).toBe(false)
    expect(foldsIntoNewer("succeeded")).toBe(true)
    expect(foldsIntoNewer("failed")).toBe(true)
  })
})
