import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"

import { carriedSession } from "./modify-carry"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000c1"
const otherId = "0a1b2c3d-0000-4000-8000-0000000000c2"
const agent = { id: agentId, version: 3 }

function turn(patch: { agent?: string; base?: number } = {}) {
  return {
    request: "Add a p95 trigger",
    draft: fixture(componentSchemas.SavedAgentDraft, {
      change: fixture(componentSchemas.SavedAgentChange, {
        agent_id: patch.agent ?? agentId,
        base_version: patch.base ?? 3,
      }),
    }),
  }
}

describe("carriedSession", () => {
  it("takes the turns of a draft made against this agent", () => {
    const turns = [turn(), turn()]
    expect(carriedSession({ turns }, agent)).toEqual({
      turns,
      staleRequests: null,
    })
  })

  it("marks the draft stale when the agent moved past its version", () => {
    expect(
      carriedSession({ turns: [turn({ base: 2 })] }, agent)?.staleRequests
    ).toEqual(["Add a p95 trigger"])
  })

  it("keeps the requests that conflicted before they made a turn", () => {
    const turns = [turn()]
    const staleRequests = ["Add a p95 trigger", "Spend less"]
    expect(carriedSession({ turns, staleRequests }, agent)).toEqual({
      turns,
      staleRequests,
    })
    expect(
      carriedSession({ turns: [], staleRequests: ["Spend less"] }, agent)
    ).toEqual({ turns: [], staleRequests: ["Spend less"] })
  })

  it("ignores turns of another agent, no turns and anything else", () => {
    expect(
      carriedSession({ turns: [turn({ agent: otherId })] }, agent)
    ).toBeUndefined()
    expect(carriedSession({ turns: [] }, agent)).toBeUndefined()
    expect(carriedSession({ turns: [{ request: 1 }] }, agent)).toBeUndefined()
    expect(carriedSession(undefined, agent)).toBeUndefined()
  })
})
