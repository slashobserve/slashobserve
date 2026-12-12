import { describe, expect, it } from "vitest"

import { threadLinksIn } from "./thread-link"

const origin = "https://observe.example.com"
const one = "0a1b2c3d-0000-4000-8000-000000000001"
const two = "0a1b2c3d-0000-4000-8000-000000000002"

describe("threadLinksIn", () => {
  it("finds a thread link of this workspace and keeps its path, search and hash", () => {
    expect(
      threadLinksIn(`see ${origin}/o/${two}?thread=${one}#top for it.`, origin)
    ).toEqual([{ id: one, href: `/o/${two}?thread=${one}#top` }])
  })

  it("leaves out other origins, links without a thread and ids that are not uuids", () => {
    const body = [
      `https://elsewhere.test/o/x?thread=${one}`,
      `${origin}/o/${two}`,
      `${origin}/o/${two}?thread=not-an-id`,
      `${origin}/o/${two}?thread=`,
    ].join(" ")
    expect(threadLinksIn(body, origin)).toEqual([])
  })

  it("lists a thread once and at most three threads", () => {
    const ids = [1, 2, 3, 4].map(
      (n) => `0a1b2c3d-0000-4000-8000-00000000000${n}`
    )
    const body = [ids[0], ids[0], ...ids]
      .map((id) => `${origin}/o/x?thread=${id}`)
      .join("\n")
    expect(threadLinksIn(body, origin).map((link) => link.id)).toEqual(
      ids.slice(0, 3)
    )
  })

  it("reads a link inside Markdown", () => {
    expect(
      threadLinksIn(`[here](${origin}/proposals/p?thread=${one})`, origin)
    ).toHaveLength(1)
  })
})
