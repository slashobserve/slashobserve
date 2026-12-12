import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"

import { carriedTurns } from "./modify-carry"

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

describe("carriedTurns", () => {
  it("takes the turns of a draft made against this agent", () => {
    const turns = [turn(), turn()]
    expect(carriedTurns({ turns }, agent)).toEqual({ turns, stale: false })
  })

  it("marks the draft stale when the agent moved past its version", () => {
    expect(carriedTurns({ turns: [turn({ base: 2 })] }, agent)?.stale).toBe(
      true
    )
  })

  it("ignores turns of another agent, no turns and anything else", () => {
    expect(
      carriedTurns({ turns: [turn({ agent: otherId })] }, agent)
    ).toBeUndefined()
    expect(carriedTurns({ turns: [] }, agent)).toBeUndefined()
    expect(carriedTurns({ turns: [{ request: 1 }] }, agent)).toBeUndefined()
    expect(carriedTurns(undefined, agent)).toBeUndefined()
  })
})
