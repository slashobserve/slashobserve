import { describe, expect, it } from "vitest"

import { ApiError } from "@/api/errors"

import {
  queueEndedText,
  queueStartingText,
  queuedTurnProblem,
  queuedView,
} from "./queued-turn"

describe("queuedTurnProblem", () => {
  it("names a run that ended and a follow-up already starting", () => {
    expect(
      queuedTurnProblem(new ApiError(409, "no_active_turn", "no active turn"))
    ).toBe(queueEndedText)
    expect(
      queuedTurnProblem(
        new ApiError(409, "queued_turn_starting", "queued turn starting")
      )
    ).toBe(queueStartingText)
  })

  it("leaves every other problem to the caller", () => {
    expect(
      queuedTurnProblem(new ApiError(400, "invalid_request", "too long"))
    ).toBeNull()
    expect(queuedTurnProblem(new Error("offline"))).toBeNull()
  })
})

describe("queuedView", () => {
  it("can be changed while it waits, and not once it starts", () => {
    expect(queuedView({ kind: "investigate", state: "waiting" })).toEqual({
      kind: "Investigate",
      state: { word: "Queued", tone: "none" },
      changes: true,
    })
    expect(queuedView({ kind: "ask", state: "starting" })).toEqual({
      kind: "Ask",
      state: { word: "Starting", tone: "running" },
      changes: false,
    })
  })
})
