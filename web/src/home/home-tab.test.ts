import { describe, expect, test } from "vitest"

import { homeRedirect, homeSearch } from "./home-tab"

describe("homeSearch", () => {
  test.each([
    ["observe", { tab: "observe" }],
    ["import", {}],
    ["ask", {}],
    [undefined, {}],
    [1, {}],
  ])("reads %j as %j", (value, search) => {
    expect(homeSearch(value)).toEqual(search)
  })
})

describe("homeRedirect", () => {
  test.each([
    ["", null],
    ["?tab=observe", null],
    ["?tab=bogus", null],
    ["?tab=import", "/import"],
    [
      "?from=now-1h&var-pod=a&var-pod=b",
      "/ask?from=now-1h&var-pod=a&var-pod=b",
    ],
    ["?tab=import&q=x", "/ask?tab=import&q=x"],
  ])("sends %j to %j", (searchStr, href) => {
    expect(homeRedirect(searchStr)).toBe(href)
  })
})
