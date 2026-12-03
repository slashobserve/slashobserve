import { describe, expect, it } from "vitest"

import { listsNoDatasource } from "./no-datasources"

describe("listsNoDatasource", () => {
  it("holds only once the list has loaded empty", () => {
    expect(listsNoDatasource(undefined)).toBe(false)
    expect(listsNoDatasource([])).toBe(true)
    expect(listsNoDatasource([{ uid: "prom" }])).toBe(false)
  })
})
