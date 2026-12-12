import { describe, expect, it } from "vitest"

import { parseChatsSearch } from "./chats-search"

const uuid = "0b0e5c9e-1111-4a6b-8c7d-9e0f1a2b3c4d"

describe("parseChatsSearch", () => {
  it("keeps a known visibility and about", () => {
    expect(
      parseChatsSearch({ visibility: "shared", about: "proposal" })
    ).toMatchObject({ visibility: "shared", about: "proposal" })
  })

  it("drops a visibility or about it does not know", () => {
    const parsed = parseChatsSearch({ visibility: "public", about: "folder" })
    expect(parsed.visibility).toBeUndefined()
    expect(parsed.about).toBeUndefined()
  })

  it("lets a dashboard take the place of an about", () => {
    const parsed = parseChatsSearch({ dashboard: uuid, about: "home" })
    expect(parsed.dashboard).toBe(uuid)
    expect(parsed.about).toBeUndefined()
  })
})

describe("parseChatsSearch saved agents", () => {
  it("drops an about of saved agents, whose runs live on the agent's page", () => {
    expect(parseChatsSearch({ about: "agent" }).about).toBeUndefined()
  })
})
