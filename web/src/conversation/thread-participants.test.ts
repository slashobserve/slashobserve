import { describe, expect, it } from "vitest"

import type { Actor } from "@/lib/author"

import { participantsLabel, threadParticipantsOf } from "./thread-participants"

function person(id: string, name: string): Actor {
  return {
    kind: "user",
    id,
    name,
    origin: "web",
    client: null,
    run_id: null,
    label: name,
  }
}

const priya = person("u-priya", "Priya Rao")
const ishan = person("u-ishan", "Ishan Das")

describe("threadParticipantsOf", () => {
  it("lists each author once, in the order they first wrote", () => {
    const viaAgent = {
      ...priya,
      run_id: "r1",
      label: "Observe Agent for Priya Rao",
    }
    const ishanAgent = {
      ...ishan,
      run_id: "r2",
      label: "Observe Agent for Ishan Das",
    }
    const claude = { ...ishan, origin: "mcp" as const, client: "Claude Code" }
    const participants = threadParticipantsOf([
      priya,
      viaAgent,
      ishan,
      priya,
      ishanAgent,
      claude,
    ])
    expect(participants.map((item) => item.label)).toEqual([
      "Priya Rao",
      "Observe Agent",
      "Ishan Das",
      "Claude Code",
    ])
    expect(participants.map((item) => item.mark.kind)).toEqual([
      "person",
      "observe-agent",
      "person",
      "outside-agent",
    ])
  })

  it("keeps a service account apart from the people", () => {
    const account: Actor = {
      ...person("sa1", "Nightly"),
      kind: "service_account",
    }
    expect(threadParticipantsOf([account])).toEqual([
      expect.objectContaining({ label: "Nightly" }),
    ])
  })
})

describe("participantsLabel", () => {
  it("names everyone in the discussion", () => {
    expect(
      participantsLabel([{ label: "Priya" }, { label: "Observe Agent" }])
    ).toBe("In this discussion: Priya, Observe Agent")
  })
})
