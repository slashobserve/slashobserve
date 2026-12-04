import { QueryObserver } from "@tanstack/react-query"
import { afterEach, describe, expect, it, vi } from "vitest"

import { testQueryClient } from "@/test/render"
import { fakeServer } from "@/test/fake-server"

import { isActive, revisionsQuery } from "./queries"

afterEach(() => {
  vi.useRealTimers()
})

describe("revisions", () => {
  it.each([
    ["queued", true],
    ["running", true],
    ["succeeded", false],
    ["failed", false],
  ] as const)("treats a %s revision as active: %s", (status, active) => {
    expect(isActive(status)).toBe(active)
  })

  it("follows every page and polls only while one is active", async () => {
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval"],
    })
    let status = "running"
    const server = fakeServer({
      "GET /dashboards/{id}/revisions": (request) =>
        request.search.includes("cursor=next")
          ? { revisions: [{ id: "r2", status }], next_cursor: null }
          : {
              revisions: [{ id: "r1", status: "succeeded" }],
              next_cursor: "next",
            },
    })
    const pages = () =>
      server.calls("GET", "/dashboards/dash1/revisions").length
    const observer = new QueryObserver(
      testQueryClient(),
      revisionsQuery("dash1")
    )
    const stop = observer.subscribe(() => {})
    await vi.advanceTimersByTimeAsync(0)
    expect(
      observer.getCurrentResult().data?.map((revision) => revision.id)
    ).toEqual(["r1", "r2"])
    expect(pages()).toBe(2)
    status = "succeeded"
    await vi.advanceTimersByTimeAsync(5000)
    expect(pages()).toBe(4)
    await vi.advanceTimersByTimeAsync(20000)
    expect(pages()).toBe(4)
    stop()
  })
})
