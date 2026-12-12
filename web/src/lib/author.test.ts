import { describe, expect, it } from "vitest"

import {
  actingLine,
  actorText,
  isObserverActor,
  markOf,
  personTint,
} from "./author"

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
  ])("says who %j acted for", (agent, line) => {
    expect(actingLine({ acting_for: priya, agent, run_id: "r1" })).toBe(line)
  })

  it.each([
    [{ kind: "mcp" as const, name: "Cursor", client: "Cursor" }, "Via Cursor"],
    [{ kind: "mcp" as const, name: "MCP", client: null }, "Via MCP"],
  ])("says a person went through the client %j", (agent, line) => {
    expect(actingLine({ acting_for: priya, agent, run_id: null })).toBe(line)
  })

  it("calls a connected agent in a run the person's agent", () => {
    const agent = { kind: "mcp" as const, name: "Claude Code", client: null }
    expect(actingLine({ acting_for: priya, agent, run_id: "r1" })).toBe(
      "Priya's agent"
    )
    expect(actingLine({ acting_for: null, agent, run_id: "r1" })).toBe(
      "Connected agent"
    )
  })

  it("says nothing when a person acted themselves", () => {
    expect(
      actingLine({ acting_for: null, agent: null, run_id: null })
    ).toBeNull()
  })

  it("keeps who an agent acted for in text that has no tooltip", () => {
    expect(
      actorText({
        label: "Observer",
        acting_for: priya,
        agent: { kind: "builtin", name: "Observer", client: null },
        run_id: "r1",
      })
    ).toBe("Observer, asked by Priya")
    expect(
      actorText({
        label: "Priya",
        acting_for: priya,
        agent: { kind: "mcp", name: "Cursor", client: "Cursor" },
        run_id: null,
      })
    ).toBe("Priya, via Cursor")
    expect(
      actorText({
        label: "Pager",
        acting_for: priya,
        agent: { kind: "a2a", name: "Pager", client: null },
        run_id: "r2",
      })
    ).toBe("Pager, A2A agent")
    expect(
      actorText({
        label: "Priya",
        acting_for: null,
        agent: null,
        run_id: null,
      })
    ).toBe("Priya")
  })
})

describe("markOf", () => {
  const who = { kind: "user" as const, id: "u1", name: "Priya" }

  it.each([
    [
      { kind: "builtin" as const, name: "Observer", client: null },
      "observe-agent",
    ],
    [
      { kind: "saved" as const, name: "Checkout watcher", client: null },
      "saved-agent",
    ],
    [{ kind: "a2a" as const, name: "Incident bot", client: null }, "a2a-agent"],
    [
      { kind: "service_account" as const, name: "pager", client: null },
      "key-agent",
    ],
    [
      { kind: "mcp" as const, name: "Cursor", client: "Cursor" },
      "client-agent",
    ],
    [
      { kind: "mcp" as const, name: "Claude Code", client: "Claude Code" },
      "claude-agent",
    ],
  ])("draws the mark of %j on an actor with a run", (agent, kind) => {
    expect(
      markOf({
        ...who,
        origin: agent.kind === "mcp" ? "mcp" : "web",
        client: agent.client,
        run_id: "r1",
        agent,
      })
    ).toMatchObject({ kind })
  })

  it("draws the person's own mark for a person acting through an MCP client", () => {
    expect(
      markOf({
        ...who,
        origin: "mcp",
        client: "Cursor",
        run_id: null,
        agent: { kind: "mcp", name: "Cursor", client: "Cursor" },
      })
    ).toMatchObject({ kind: "person", text: "PR", tint: personTint(who.id) })
  })

  it("keeps the person's mark when no agent is sent for an MCP action", () => {
    expect(
      markOf({
        ...who,
        origin: "mcp",
        client: "Cursor",
        run_id: null,
        agent: null,
      })
    ).toMatchObject({ kind: "person", text: "PR" })
  })

  it("falls back to the run and the origin when no agent is sent", () => {
    const base = { ...who, origin: null, client: null, agent: null }
    expect(markOf({ ...base, run_id: "r1" })).toMatchObject({
      kind: "observe-agent",
    })
    expect(markOf({ ...base, run_id: null })).toMatchObject({
      kind: "person",
      text: "PR",
    })
  })
})

describe("isObserverActor", () => {
  it.each([
    [{ kind: "builtin" as const, name: "Observer", client: null }, true],
    [{ kind: "saved" as const, name: "Checkout watcher", client: null }, false],
    [{ kind: "a2a" as const, name: "Incident bot", client: null }, false],
    [{ kind: "service_account" as const, name: "pager", client: null }, false],
    [{ kind: "mcp" as const, name: "Cursor", client: "Cursor" }, false],
  ])("reads a run of the %j agent as the Observer: %s", (agent, observer) => {
    expect(isObserverActor({ run_id: "r1", agent })).toBe(observer)
  })

  it("falls back to the run when no agent is sent", () => {
    expect(isObserverActor({ run_id: "r1" })).toBe(true)
    expect(isObserverActor({ run_id: null })).toBe(false)
  })
})
