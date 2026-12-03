import { describe, expect, it } from "vitest"

import {
  compareClaims,
  dayWord,
  movedCountText,
  sameWindowDayBefore,
  versionText,
} from "./versions"

const now = new Date("2026-12-03T15:49:00Z")

function claim(text: string, value: number | null) {
  return {
    text,
    figures:
      value === null
        ? []
        : [{ text: `${value}/min`, value, unit: "/min", quantity: "5xx" }],
    evidence: [],
    inferred: false,
  }
}

describe("versionText", () => {
  it("names the day and the window a version read", () => {
    expect(dayWord("2026-12-03T10:00:00Z", now, "UTC")).toBe("Today")
    expect(dayWord("2026-12-02T10:00:00Z", now, "UTC")).toBe("Yesterday")
    expect(dayWord("2026-11-14T10:00:00Z", now, "UTC")).toBe("14 Nov")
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
})

describe("compareClaims", () => {
  it("marks the claims whose numbers moved", () => {
    const rows = compareClaims(
      [claim("5xx 10/min", 10), claim("declines steady", null)],
      [
        claim("5xx 37/min", 37),
        claim("declines steady", null),
        claim("gateway down", 74),
      ]
    )
    expect(rows.map((row) => row.moved)).toEqual([true, false, true])
    expect(movedCountText(rows)).toBe("2 claims' numbers moved.")
    expect(movedCountText([])).toBe("No claim's numbers moved.")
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
