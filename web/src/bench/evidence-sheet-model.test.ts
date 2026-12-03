import { describe, expect, it } from "vitest"

import {
  sheetDismisses,
  sheetDrag,
  sheetDragStarts,
} from "./evidence-sheet-model"

describe("sheetDrag", () => {
  it("measures only a downward drag", () => {
    expect(sheetDrag(100, 160)).toBe(60)
    expect(sheetDrag(100, 40)).toBe(0)
  })
})

describe("sheetDragStarts", () => {
  it("leaves a tap on a tab as a tap", () => {
    expect(sheetDragStarts(4)).toBe(false)
    expect(sheetDragStarts(8)).toBe(false)
    expect(sheetDragStarts(9)).toBe(true)
  })
})

describe("sheetDismisses", () => {
  it("closes a tall sheet after 96 px", () => {
    expect(sheetDismisses(95, 724)).toBe(false)
    expect(sheetDismisses(96, 724)).toBe(true)
  })

  it("closes a short sheet after a quarter of its height", () => {
    expect(sheetDismisses(49, 200)).toBe(false)
    expect(sheetDismisses(50, 200)).toBe(true)
  })
})
