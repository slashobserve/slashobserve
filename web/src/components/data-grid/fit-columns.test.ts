import { describe, expect, it, vi } from "vitest"

import { fitColumnsToContent } from "./fit-columns"

function fakeApi(widths: number[], destroyed = false) {
  const autoSizeAllColumns = vi.fn()
  const sizeColumnsToFit = vi.fn()
  const api = {
    isDestroyed: () => destroyed,
    autoSizeAllColumns,
    sizeColumnsToFit,
    getColumns: () => widths.map((width) => ({ getActualWidth: () => width })),
  }
  return {
    api: api as unknown as Parameters<typeof fitColumnsToContent>[0],
    autoSizeAllColumns,
    sizeColumnsToFit,
  }
}

describe("fitColumnsToContent", () => {
  it("fills the width when the content is narrower", () => {
    const { api, autoSizeAllColumns, sizeColumnsToFit } = fakeApi([100, 120])
    fitColumnsToContent(api, 1000)
    expect(autoSizeAllColumns).toHaveBeenCalledOnce()
    expect(sizeColumnsToFit).toHaveBeenCalledWith(1000)
  })

  it("keeps the content widths when they already overflow", () => {
    const { api, sizeColumnsToFit } = fakeApi([600, 600])
    fitColumnsToContent(api, 1000)
    expect(sizeColumnsToFit).not.toHaveBeenCalled()
  })

  it("leaves the columns as they are while the width is unknown", () => {
    const { api, autoSizeAllColumns, sizeColumnsToFit } = fakeApi([100, 120])
    fitColumnsToContent(api, 0)
    expect(autoSizeAllColumns).not.toHaveBeenCalled()
    expect(sizeColumnsToFit).not.toHaveBeenCalled()
  })

  it("does nothing once the grid is destroyed", () => {
    const { api, autoSizeAllColumns } = fakeApi([100], true)
    fitColumnsToContent(api, 1000)
    expect(autoSizeAllColumns).not.toHaveBeenCalled()
  })
})
