import { renderHook } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { useChatScroll, usePinnedPadding } from "./chat-scroll"

let resized: (() => void)[] = []

class FakeResizeObserver {
  private readonly callback: () => void

  constructor(callback: () => void) {
    this.callback = callback
  }

  observe() {
    resized.push(this.callback)
  }

  disconnect() {
    resized = resized.filter((callback) => callback !== this.callback)
  }
}

function resize() {
  for (const callback of resized) callback()
}

type Box = { top: number; height: number }

function sized(element: HTMLElement, box: () => Box) {
  element.getBoundingClientRect = () => {
    const { top, height } = box()
    return new DOMRect(0, top, 600, height)
  }
}

function scroller({
  scrollHeight = 2000,
  clientHeight = 500,
}: { scrollHeight?: number; clientHeight?: number } = {}) {
  const parent = document.createElement("div")
  parent.style.overflowY = "auto"
  let top = 0
  Object.defineProperty(parent, "scrollTop", {
    get: () => top,
    set: (value: number) => {
      top = Math.max(0, Math.min(value, scrollHeight - clientHeight))
    },
    configurable: true,
  })
  Object.defineProperty(parent, "scrollHeight", {
    get: () => scrollHeight,
    configurable: true,
  })
  Object.defineProperty(parent, "clientHeight", { value: clientHeight })
  sized(parent, () => ({ top: 0, height: clientHeight }))
  const list = document.createElement("ol")
  parent.append(list)
  document.body.append(parent)
  return {
    parent,
    list,
    grow: (by: number) => {
      scrollHeight += by
    },
  }
}

function turn(list: HTMLElement, id: string, box: () => Box) {
  const item = document.createElement("li")
  item.dataset.request = id
  sized(item, box)
  list.append(item)
  return item
}

beforeEach(() => {
  resized = []
  vi.stubGlobal("ResizeObserver", FakeResizeObserver)
})

afterEach(() => {
  document.body.replaceChildren()
  vi.unstubAllGlobals()
})

describe("chat scroll", () => {
  it("opens at the end and follows new turns while pinned there", () => {
    const { parent, list, grow } = scroller()
    turn(list, "r1", () => ({ top: 100, height: 300 }))
    renderHook(() => useChatScroll({ current: list }, ""))
    expect(parent.scrollTop).toBe(1500)
    grow(400)
    turn(list, "r2", () => ({ top: 400, height: 400 }))
    resize()
    expect(parent.scrollTop).toBe(1900)
  })

  it("stops following once scrolled up and follows again at the end", () => {
    const { parent, list, grow } = scroller()
    turn(list, "r1", () => ({ top: 0, height: 300 }))
    renderHook(() => useChatScroll({ current: list }, ""))
    parent.scrollTop = 600
    parent.dispatchEvent(new Event("scroll"))
    parent.dispatchEvent(new Event("scroll"))
    grow(200)
    turn(list, "r2", () => ({ top: 0, height: 200 }))
    resize()
    expect(parent.scrollTop).toBe(600)
    parent.scrollTop = 1700
    parent.dispatchEvent(new Event("scroll"))
    grow(200)
    const busy = document.createElement("p")
    busy.setAttribute("aria-busy", "true")
    list.append(busy)
    resize()
    expect(parent.scrollTop).toBe(1900)
  })

  it("scrolls a turn far below into view and leaves one already in view", () => {
    const far = scroller()
    turn(far.list, "r1", () => ({ top: 0, height: 100 }))
    turn(far.list, "r2", () => ({ top: 900, height: 100 }))
    renderHook(() => useChatScroll({ current: far.list }, "r2"))
    expect(far.parent.scrollTop).toBe(900)
    document.body.replaceChildren()
    const near = scroller()
    turn(near.list, "r1", () => ({ top: 100, height: 100 }))
    renderHook(() => useChatScroll({ current: near.list }, "r1"))
    expect(near.parent.scrollTop).toBe(0)
  })

  it("does not follow growth after opening on an earlier turn until pinned", () => {
    const { parent, list, grow } = scroller()
    turn(list, "r1", () => ({ top: 900, height: 100 }))
    const { result } = renderHook(() => useChatScroll({ current: list }, "r1"))
    grow(300)
    resize()
    expect(parent.scrollTop).toBe(900)
    result.current()
    expect(parent.scrollTop).toBe(1800)
  })

  it("does nothing without a list, a target or a scrolling parent", () => {
    const pin = renderHook(() => useChatScroll({ current: null }, "")).result
      .current
    expect(() => {
      pin()
    }).not.toThrow()
    const loose = document.createElement("ol")
    document.body.append(loose)
    renderHook(() => useChatScroll({ current: loose }, ""))
    renderHook(() => useChatScroll({ current: loose }, null))
    expect(resized).toHaveLength(0)
  })

  it("pads the scroller for a sticky bar and removes the padding after", () => {
    const { parent, list } = scroller()
    Object.defineProperty(list, "offsetHeight", { value: 48 })
    list.style.top = "8px"
    const { unmount } = renderHook(() => {
      usePinnedPadding({ current: list })
    })
    expect(parent.style.scrollPaddingTop).toBe("56px")
    unmount()
    expect(parent.style.scrollPaddingTop).toBe("")
    renderHook(() => {
      usePinnedPadding({ current: null })
    })
    const loose = document.createElement("div")
    document.body.append(loose)
    renderHook(() => {
      usePinnedPadding({ current: loose })
    })
    expect(resized).toHaveLength(0)
  })
})
