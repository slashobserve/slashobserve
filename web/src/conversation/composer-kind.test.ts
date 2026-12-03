import { describe, expect, it } from "vitest"

import {
  agentModelText,
  allowedKinds,
  asRevise,
  chosenKind,
  sentCommand,
} from "./composer-kind"

describe("allowedKinds", () => {
  it("always offers Ask, Investigate to who may start one, and Revise only on a dashboard", () => {
    expect(allowedKinds({ canInvestigate: true, onDashboard: true })).toEqual([
      "ask",
      "investigate",
      "revise",
    ])
    expect(allowedKinds({ canInvestigate: false, onDashboard: false })).toEqual(
      ["ask"]
    )
  })
})

describe("chosenKind", () => {
  it("keeps a picked kind, else the default, else Ask", () => {
    const all = ["ask", "investigate", "revise"] as const
    expect(chosenKind("revise", "ask", all)).toBe("revise")
    expect(chosenKind(null, "investigate", all)).toBe("investigate")
    expect(chosenKind("revise", "investigate", ["ask"])).toBe("ask")
  })
})

describe("sentCommand", () => {
  it("lets /import win and sends Investigate as the investigate command", () => {
    expect(sentCommand("investigate", "import")).toBe("import")
    expect(sentCommand("investigate", null)).toBe("investigate")
    expect(sentCommand("revise", null)).toBeNull()
  })
})

describe("asRevise", () => {
  it("turns an ask about a dashboard into a revise without a window", () => {
    expect(
      asRevise({
        via: "chat.turn",
        opens: "same",
        input: {
          kind: "ask",
          prompt: "add a p95 row",
          clientId: "c",
          chatId: "chat",
          dashboardId: "d",
          from: "now-1h",
          to: "now",
          asOf: "1700000000000",
          panelId: "p1",
          services: ["checkout"],
        },
      })
    ).toEqual({
      via: "chat.turn",
      opens: "same",
      input: {
        kind: "revise",
        prompt: "add a p95 row",
        clientId: "c",
        chatId: "chat",
        dashboardId: "d",
        services: ["checkout"],
      },
    })
  })

  it("leaves a send with no dashboard as it is", () => {
    const send = {
      via: "chat.turn" as const,
      opens: "chat" as const,
      input: { kind: "ask" as const, prompt: "hi" },
    }
    expect(asRevise(send)).toBe(send)
  })
})

describe("agentModelText", () => {
  it("names the model and the effort", () => {
    expect(agentModelText({ model: "m", effort: "medium" })).toBe("m, medium")
    expect(agentModelText({ model: "m", effort: null })).toBe("m")
    expect(agentModelText({ model: null, effort: "low" })).toBeNull()
  })
})
