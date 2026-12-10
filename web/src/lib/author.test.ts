import { describe, expect, it } from "vitest"

import { actingLine, actorText } from "./author"

const priya = { kind: "user" as const, id: "u1", name: "Priya" }

describe("actingLine", () => {
  it.each([
    [
      { kind: "builtin" as const, name: "Observer", client: null },
      "Asked by Priya",
    ],
    [
      { kind: "service_account" as const, name: "Pager", client: null },
      "Service account",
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

  it("keeps who an agent acted for in text that has no tooltip", () => {
    expect(
      actorText({
        label: "Observer",
        acting_for: priya,
        agent: { kind: "builtin", name: "Observer", client: null },
      })
    ).toBe("Observer, asked by Priya")
    expect(
      actorText({
        label: "Priya",
        acting_for: priya,
        agent: { kind: "mcp", name: "Cursor", client: "Cursor" },
      })
    ).toBe("Priya, via Cursor")
    expect(
      actorText({
        label: "Pager",
        acting_for: priya,
        agent: { kind: "a2a", name: "Pager", client: null },
      })
    ).toBe("Pager, A2A agent")
    expect(actorText({ label: "Priya", acting_for: null, agent: null })).toBe(
      "Priya"
    )
  })
})
