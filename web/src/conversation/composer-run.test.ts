import { describe, expect, it } from "vitest"

import {
  defaultKindAfter,
  followUpPlaceholder,
  queueHint,
  sendingDuringRun,
  waitHint,
} from "./composer-run"

const turn = {
  intent: "ask" as const,
  base_version: null,
  comment_id: null,
}

describe("sendingDuringRun", () => {
  it("sends freely with no run", () => {
    expect(sendingDuringRun(false, false)).toEqual({ sends: true, hint: null })
  })

  it("waits in a chat about nothing and sends behind the run on a dashboard", () => {
    expect(sendingDuringRun(true, false, false)).toEqual({
      sends: false,
      hint: waitHint,
    })
    expect(sendingDuringRun(true, true, false)).toEqual({
      sends: true,
      hint: queueHint,
    })
    expect(sendingDuringRun(true, false, true)).toEqual({
      sends: true,
      hint: queueHint,
    })
  })
})

describe("defaultKindAfter", () => {
  it("follows a running investigation and a revise, and asks after an answer", () => {
    expect(defaultKindAfter(undefined, false)).toBe("ask")
    expect(
      defaultKindAfter(
        { ...turn, kind: "investigate", status: "running" },
        false
      )
    ).toBe("investigate")
    expect(
      defaultKindAfter(
        { ...turn, kind: "investigate", status: "succeeded" },
        false
      )
    ).toBe("ask")
    expect(
      defaultKindAfter(
        { ...turn, kind: "investigate", status: "succeeded" },
        true
      )
    ).toBe("investigate")
    expect(
      defaultKindAfter(
        { ...turn, intent: "apply", base_version: 7, status: "succeeded" },
        false
      )
    ).toBe("revise")
  })
})

describe("followUpPlaceholder", () => {
  const base = {
    active: false,
    kind: "ask" as const,
    about: null,
    dashboardTitle: undefined,
    replaying: false,
    afterFinding: false,
    scoped: true,
    narrow: false,
    sendsDuringRun: false,
  }

  it.each([
    [{}, "Ask a follow-up about the same scope"],
    [{ narrow: true }, "Ask a follow-up"],
    [{ active: true }, "Ask a follow-up when this run ends"],
    [{ active: true, sendsDuringRun: true }, "Queue a follow-up"],
    [{ afterFinding: true }, "Ask about this finding"],
    [
      { kind: "revise", about: "dashboard", dashboardTitle: "Checkout" },
      "Describe another change to Checkout",
    ],
    [
      { kind: "investigate", replaying: true },
      "Investigate inside the replay window",
    ],
    [{ about: "observation" }, "Ask about this observation"],
    [{ scoped: false }, "Ask a follow-up, or describe a dashboard to build"],
  ] as const)("reads %o as %s", (patch, text) => {
    expect(followUpPlaceholder({ ...base, ...patch })).toBe(text)
  })
})
