import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"

import {
  asksBlocked,
  chosenCommentAgent,
  commentAgentToken,
  type CommentAsk,
} from "./comment-ask"
import { ungated } from "./delivery"
import {
  commentDetailOf,
  observerResponder,
  type AgentListItem,
} from "./responder"
import { askedBody } from "./use-composer"

function agent(
  id: string,
  kind: "builtin" | "saved" | "mcp" | "service_account" | "a2a",
  extra: { grant_id?: string; service_account_id?: string } = {}
) {
  return fixture(componentSchemas.AgentListItem, {
    id,
    kind,
    name: `Agent ${id}`,
    ...extra,
  })
}

function ask(on: boolean, token: string | null): CommentAsk {
  return {
    shown: true,
    ticked: on,
    tickable: true,
    on,
    setTicked: () => undefined,
    picker: {
      active: true,
      groups: [],
      current: observerResponder,
      choose: () => undefined,
      pick: null,
      resolving: false,
      locked: false,
      reset: () => undefined,
    },
    token,
    agentName: "Observer",
  }
}

describe("commentAgentToken", () => {
  it("names each kind the way a mention does", () => {
    expect(commentAgentToken(agent("o1", "builtin"))).toBe("@observer")
    expect(commentAgentToken(agent("c1", "mcp", { grant_id: "g1" }))).toBe(
      "@[Agent c1](grant:g1)"
    )
    const account = agent("b1", "service_account", { service_account_id: "k1" })
    expect(commentAgentToken(account)).toBe("@[Agent b1](service_account:k1)")
    const a2a = agent("a1", "a2a")
    expect(commentAgentToken(a2a)).toBe("@[Agent a1](agent:a1)")
    const saved = agent("s1", "saved")
    expect(commentAgentToken(saved)).toBe("@[Agent s1](agent:s1)")
  })

  it("has no token for a connection without its id", () => {
    expect(commentAgentToken(agent("c1", "mcp"))).toBeNull()
  })
})

describe("chosenCommentAgent", () => {
  const agents = [agent("o1", "builtin"), agent("c1", "mcp")]

  it("takes the remembered agent, then the default, then the first", () => {
    expect(chosenCommentAgent(agents, "o1", "c1")?.id).toBe("c1")
    expect(chosenCommentAgent(agents, "o1", "gone")?.id).toBe("o1")
    expect(chosenCommentAgent(agents, null, undefined)?.id).toBe("o1")
    expect(chosenCommentAgent([], null, undefined)).toBeNull()
  })
})

describe("askedBody", () => {
  it("adds the agent when asking and the text names no agent", () => {
    expect(askedBody("Why?", ask(true, "@observer"))).toBe("Why? @observer")
  })

  it("leaves a body that already asks an agent", () => {
    expect(askedBody("Why @observer?", ask(true, "@[A](grant:g1)"))).toBe(
      "Why @observer?"
    )
  })

  it("adds nothing when unticked, empty or without a token", () => {
    expect(askedBody("Why?", ask(false, "@observer"))).toBe("Why?")
    expect(askedBody("", ask(true, "@observer"))).toBe("")
    expect(askedBody("Why?", ask(true, null))).toBe("Why?")
    expect(askedBody("Why?", undefined)).toBe("Why?")
  })
})

describe("asksBlocked", () => {
  it("blocks on an older version", () => {
    const gate = { ...ungated, pinned: true }
    expect(asksBlocked(gate, observerResponder)).toBe(true)
  })

  it("blocks a model agent while no model is connected", () => {
    const gate = { ...ungated, agentAvailable: false }
    expect(asksBlocked(gate, observerResponder)).toBe(true)
    expect(
      asksBlocked(gate, { kind: "mcp", id: "c1", name: "C", ownerId: null })
    ).toBe(false)
  })

  it("lets an open version ask", () => {
    expect(asksBlocked(ungated, observerResponder)).toBe(false)
  })
})

describe("commentDetailOf", () => {
  const detail = commentDetailOf("u1")
  const mine = { kind: "user" as const, id: "u1", name: "Ada" }
  const theirs = { kind: "user" as const, id: "u2", name: "Ben" }

  function listed(overrides: Partial<AgentListItem>) {
    return fixture(componentSchemas.AgentListItem, overrides)
  }

  it("marks the default, the person's own saved agents and proposing agents", () => {
    expect(detail(agent("o1", "builtin"), true)).toBe("Default")
    expect(detail(listed({ kind: "saved", owner: mine }), false)).toBe("Yours")
    expect(detail(listed({ kind: "saved", owner: theirs }), false)).toBe("")
    const proposing = listed({ kind: "a2a", write_mode: "propose" })
    expect(detail(proposing, false)).toBe("Proposes only")
  })

  it("keeps the shared detail for the other kinds", () => {
    const direct = listed({ kind: "a2a", role: "editor", write_mode: "direct" })
    expect(detail(direct, false)).toBe("Editor")
  })
})
