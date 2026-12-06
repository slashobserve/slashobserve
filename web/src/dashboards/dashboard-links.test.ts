import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

describe("anchorProps in a workspace", () => {
  let links: typeof import("./dashboard-links")

  beforeEach(async () => {
    history.replaceState(null, "", "/w/payments/d/1")
    vi.resetModules()
    links = await import("./dashboard-links")
  })

  afterEach(() => {
    history.replaceState(null, "", "/")
  })

  it("adds the base to a root path and never twice", () => {
    for (const href of ["/d/2", "/w/payments/d/2"]) {
      expect(
        links.anchorProps({ title: "Next", href, newTab: false }).href
      ).toBe("/w/payments/d/2")
    }
  })
})
