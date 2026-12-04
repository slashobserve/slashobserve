import { describe, expect, it } from "vitest"

import { liveRegionText } from "./live-region"
import { lowerFirst, nameParts } from "./text"
import { withoutKeys } from "./without-keys"

describe("lowerFirst", () => {
  it.each([
    ["Query failed", "query failed"],
    ["", ""],
    ["a", "a"],
  ])("lowers the first letter of %j", (text, lowered) => {
    expect(lowerFirst(text)).toBe(lowered)
  })
})

describe("nameParts", () => {
  it.each([
    ["http_requests_total", ["http_", "requests_", "total"]],
    ["service.name", ["service.", "name"]],
    ["requestCount2XX", ["request", "Count2", "XX"]],
    ["plain", ["plain"]],
  ])("splits %j where a line may break", (name, parts) => {
    expect(nameParts(name)).toEqual(parts)
  })
})

describe("liveRegionText", () => {
  it("alternates a trailing no-break space so a repeated message is spoken again", () => {
    expect(liveRegionText("Saved", 0)).toBe("Saved")
    expect(liveRegionText("Saved", 1)).toBe("Saved ")
    expect(liveRegionText("", 1)).toBe("")
  })
})

describe("withoutKeys", () => {
  it("copies a value without the named keys", () => {
    const value = { a: 1, b: 2, c: 3 }
    expect(withoutKeys(value, ["a", "c"])).toEqual({ b: 2 })
    expect(value).toEqual({ a: 1, b: 2, c: 3 })
  })
})
