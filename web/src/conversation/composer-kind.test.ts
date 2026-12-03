import { describe, expect, it } from "vitest"

import {
  agentModelText,
  allowedKinds,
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

describe("agentModelText", () => {
  it("names the model and the effort", () => {
    expect(agentModelText({ model: "m", effort: "medium" })).toBe("m, medium")
    expect(agentModelText({ model: "m", effort: null })).toBe("m")
    expect(agentModelText({ model: null, effort: "low" })).toBeNull()
  })
})
