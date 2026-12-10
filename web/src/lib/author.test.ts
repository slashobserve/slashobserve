import { describe, expect, it } from "vitest"

import { actingLine } from "./author"

const priya = { kind: "user" as const, id: "u1", name: "Priya" }

describe("actingLine", () => {
  it.each([
    [
      { kind: "builtin" as const, name: "Observer", client: null },
      "Asked by Priya",
    ],
    [
      {
        kind: "connected" as const,
        name: "Claude Code",
        client: "Claude Code",
      },
      "Priya's agent",
    ],
    [
      { kind: "saved" as const, name: "Checkout watcher", client: null },
      "Priya's saved agent",
    ],
    [{ kind: "a2a" as const, name: "Pager", client: null }, "A2A agent"],
    [{ kind: "mcp" as const, name: "Cursor", client: "Cursor" }, "Via Cursor"],
    [{ kind: "mcp" as const, name: "MCP", client: null }, "Via MCP"],
  ])("says who %j acted for", (agent, line) => {
    expect(actingLine({ acting_for: priya, agent })).toBe(line)
  })

  it("says nothing when a person acted themselves", () => {
    expect(actingLine({ acting_for: null, agent: null })).toBeNull()
  })
})
