import { describe, expect, it } from "vitest"

import type { Anchor } from "../anchors"
import {
  hides,
  hitTest,
  locate,
  rangeTest,
  type TimeseriesAnchorLayout,
} from "./anchors"

const layout: TimeseriesAnchorLayout = {
  body: { width: 220, height: 120 },
  plot: { x: 10, y: 10, width: 200, height: 100 },
  xMin: 0,
  xMax: 100,
  xs: [0, 50, 100],
  series: [
    {
      name: "api",
      labels: { job: "api" },
      ys: [90, 50, 10],
      values: [1, 5, 9],
      format: (value) => `${String(value)} ms`,
    },
    {
      name: "web",
      labels: {},
      ys: [null, 80, 80],
      values: [null, 2, null],
      format: String,
    },
  ],
  hidden: [{ job: "db" }],
}

const iso = (seconds: number) => new Date(seconds * 1000).toISOString()
const pos = { x: 0, y: 0 }

describe("timeseries anchors", () => {
  it.each<[string, { x: number; y: number }, Partial<Anchor> | null]>([
    [
      "a point near a sample",
      { x: 110, y: 62 },
      { kind: "point", from: iso(50), series: { job: "api" }, shown: "5 ms" },
    ],
    [
      "a point without a value",
      { x: 210, y: 92 },
      { kind: "point", from: iso(100), series: { name: "web" } },
    ],
    [
      "a line between samples",
      { x: 60, y: 82 },
      { kind: "series", series: { job: "api" } },
    ],
    [
      "a time away from every line",
      { x: 60, y: 20 },
      { kind: "time", from: iso(0) },
    ],
    ["nothing outside the plot", { x: 5, y: 5 }, null],
  ])("hit-tests %s", (_name, point, expected) => {
    const hit = hitTest(layout, point)
    if (expected === null) expect(hit).toBeNull()
    else expect(hit).toEqual(expect.objectContaining(expected))
  })

  it("hit-tests a time when there are no samples", () => {
    expect(
      hitTest({ ...layout, xs: [], series: [] }, { x: 110, y: 50 })
    ).toEqual(expect.objectContaining({ kind: "time", from: iso(50) }))
    expect(
      hitTest({ ...layout, xMax: Number.NaN }, { x: 110, y: 50 })
    ).toBeNull()
  })

  it("tests a range either way round", () => {
    const range = { kind: "range", from: iso(25), to: iso(75) }
    expect(rangeTest(layout, { x: 60, y: 50 }, { x: 160, y: 50 })).toEqual(
      expect.objectContaining(range)
    )
    expect(rangeTest(layout, { x: 160, y: 50 }, { x: 60, y: 50 })).toEqual(
      expect.objectContaining(range)
    )
    expect(rangeTest(layout, { x: 0, y: 0 }, { x: 60, y: 50 })).toBeNull()
  })

  it.each<[string, Anchor, object | null]>([
    [
      "a point",
      { kind: "point", pos, from: iso(50), series: { job: "api" } },
      { x: 98, y: 48 },
    ],
    [
      "a point where its series has no value",
      { kind: "point", pos, from: iso(0), series: { name: "web" } },
      null,
    ],
    [
      "a point of an unknown series",
      { kind: "point", pos, from: iso(50), series: { job: "x" } },
      null,
    ],
    [
      "a point outside the window",
      { kind: "point", pos, from: iso(500), series: { job: "api" } },
      null,
    ],
    [
      "a series at the anchor",
      { kind: "series", pos: { x: 0.5, y: 0 }, series: { job: "api" } },
      { x: 98, y: 48 },
    ],
    [
      "a series at its first value",
      { kind: "series", pos: { x: 0, y: 0 }, series: { name: "web" } },
      { x: 98, y: 78 },
    ],
    ["a time", { kind: "time", pos, from: iso(50) }, { x: 109, width: 2 }],
    ["a time outside", { kind: "time", pos, from: iso(-5) }, null],
    [
      "a range clipped to the window",
      { kind: "range", pos, from: iso(-50), to: iso(50) },
      { x: 9, width: 102 },
    ],
    [
      "a range outside",
      { kind: "range", pos, from: iso(200), to: iso(300) },
      null,
    ],
    ["an unknown kind", { kind: "row", pos }, null],
  ])("locates %s", (_name, anchor, rect) => {
    const found = locate(layout, anchor)
    if (rect === null) expect(found).toBeNull()
    else expect(found).toEqual(expect.objectContaining(rect))
  })

  it.each<[string, Anchor, boolean]>([
    ["a hidden series", { kind: "series", pos, series: { job: "db" } }, true],
    ["a shown series", { kind: "series", pos, series: { job: "api" } }, false],
    ["a point out of range", { kind: "point", pos, from: iso(101) }, true],
    ["a time in range", { kind: "time", pos, from: iso(1) }, false],
    [
      "a range after the window",
      { kind: "range", pos, from: iso(101), to: iso(102) },
      true,
    ],
    [
      "a range overlapping",
      { kind: "range", pos, from: iso(-1), to: iso(1) },
      false,
    ],
  ])("decides whether %s is hidden", (_name, anchor, hidden) => {
    expect(hides(layout, anchor)).toBe(hidden)
  })
})
