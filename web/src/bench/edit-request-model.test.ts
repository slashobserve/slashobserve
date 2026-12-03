import { describe, expect, it } from "vitest"

import { editedRunPlan } from "./edit-request-model"

const dashboard = { kind: "dashboard" as const, id: "d1" }

describe("editedRunPlan", () => {
  it("asks the edited question as the chat's next turn", () => {
    expect(
      editedRunPlan(
        { kind: "Ask", dashboardId: null },
        "  Which routes are slowest?  ",
        "c1",
        null,
        "k1"
      )
    ).toEqual({
      via: "chat.turn",
      input: {
        prompt: "Which routes are slowest?",
        clientId: "k1",
        chatId: "c1",
        kind: "ask",
      },
      opens: "same",
    })
  })

  it("keeps an investigation an investigation about the same subject", () => {
    const plan = editedRunPlan(
      { kind: "Investigate", dashboardId: "d1" },
      "Why did errors jump at 20:41?",
      "c1",
      dashboard,
      "k1"
    )
    expect(plan).toMatchObject({
      via: "chat.turn",
      input: { kind: "investigate", dashboardId: "d1", chatId: "c1" },
    })
  })

  it("sends an edited revise as a revise of the same dashboard", () => {
    expect(
      editedRunPlan(
        { kind: "Revise", dashboardId: "d1" },
        "Add a p95 latency row",
        "c1",
        dashboard,
        "k1"
      )
    ).toEqual({
      via: "chat.turn",
      input: {
        kind: "revise",
        prompt: "Add a p95 latency row",
        dashboardId: "d1",
        chatId: "c1",
        clientId: "k1",
      },
      opens: "same",
    })
  })

  it("refuses an empty request", () => {
    expect(
      editedRunPlan({ kind: "Ask", dashboardId: null }, "  ", "c1", null, "k1")
    ).toEqual({ error: "Write the request first." })
  })
})
