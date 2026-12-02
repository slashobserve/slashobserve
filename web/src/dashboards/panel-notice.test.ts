import { describe, expect, it } from "vitest"

import { panelNotice, unappliedNotice } from "./panel-notice"
import type { FailingQuery } from "./panel-stale"

const at = Date.UTC(2026, 10, 26, 9, 5, 30)

function query(patch: Partial<FailingQuery>): FailingQuery {
  return {
    data: {},
    isError: false,
    failureCount: 0,
    error: null,
    failureReason: null,
    dataUpdatedAt: at,
    ...patch,
  }
}

describe("unappliedNotice", () => {
  it.each([
    [undefined, undefined],
    [[], undefined],
    [["service"], "Filter not applied: service"],
    [["service", "host"], "Filters not applied: service, host"],
  ])("names %j as %j", (keys, want) => {
    expect(unappliedNotice(keys)).toBe(want)
  })
})

describe("panelNotice", () => {
  it("is absent when the data is fresh and every filter applied", () => {
    expect(panelNotice(query({}), undefined, "UTC", "UTC")).toBe(undefined)
  })

  it("names the filters the data was not filtered by", () => {
    expect(panelNotice(query({}), ["service"], "UTC", "UTC")).toBe(
      "Filter not applied: service"
    )
  })

  it("puts the old-data line first when both apply", () => {
    const failed = query({ isError: true, error: new Error("boom") })
    expect(panelNotice(failed, ["service"], "UTC", "UTC")).toMatch(
      /^Showing data from .*; the last refresh failed: boom; Filter not applied: service$/
    )
  })
})
