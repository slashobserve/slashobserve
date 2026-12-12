import { describe, expect, it } from "vitest"

import {
  actingLine,
  actorText,
  isObserverActor,
  markOf,
  personTint,
  markOfParticipant,
  markOfParty,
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

  it("draws the client mark for a connected agent even with no run", () => {
    expect(
      markOf({
        ...who,
        origin: "mcp",
        client: "Cursor",
        run_id: null,
        agent: { kind: "mcp", name: "Cursor", client: "Cursor" },
      })
    ).toMatchObject({ kind: "client-agent", text: "CU" })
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

describe("markOfParty", () => {
  it("marks Observer, a named agent, a key and a person", () => {
    expect(
      markOfParty({ kind: "agent", id: "a1", name: "Observer" }).kind
    ).toBe("observe-agent")
    expect(
      markOfParty({ kind: "agent", id: "a2", name: "Checkout watcher" }).kind
    ).toBe("saved-agent")
    expect(
      markOfParty({ kind: "service_account", id: "k1", name: "Pager" }).kind
    ).toBe("key-agent")
    const person = markOfParty({ kind: "user", id: "u1", name: "Priya Rao" })
    expect(person).toMatchObject({ kind: "person", text: "PR" })
    expect(
      markOfParty({ kind: "person", id: "u1", name: "Priya Rao" })
    ).toEqual(person)
  })
})

describe("markOfParticipant", () => {
  const base = { id: "p1", name: "Priya Rao", agent_kind: null, client: null }

  it("marks each kind of agent by its agent_kind", () => {
    expect(
      markOfParticipant({ ...base, kind: "agent", agent_kind: "builtin" }).kind
    ).toBe("observe-agent")
    expect(
      markOfParticipant({ ...base, kind: "agent", agent_kind: "saved" }).kind
    ).toBe("saved-agent")
    expect(
      markOfParticipant({ ...base, kind: "agent", agent_kind: "a2a" }).kind
    ).toBe("a2a-agent")
    expect(
      markOfParticipant({
        ...base,
        kind: "agent",
        agent_kind: "service_account",
      }).kind
    ).toBe("key-agent")
    expect(
      markOfParticipant({
        ...base,
        kind: "agent",
        agent_kind: "mcp",
        client: "Claude Code",
      }).kind
    ).toBe("claude-agent")
  })

  it("derives a person's tint from the id and falls back for a gone agent", () => {
    expect(markOfParticipant({ ...base, kind: "user" })).toEqual({
      kind: "person",
      text: "PR",
      tint: personTint("p1"),
    })
    expect(markOfParticipant({ ...base, id: null, kind: "agent" }).kind).toBe(
      "saved-agent"
    )
    expect(markOfParticipant({ ...base, kind: "service_account" }).kind).toBe(
      "key-agent"
    )
  })
})
