import { describe, expect, it } from "vitest"

import { failureAdminLink, failureText, stepRefusalText } from "./failure-text"

describe("failureText", () => {
  it("explains a known code and what to do next", () => {
    expect(failureText("rate_limited")).toEqual({
      meaning: "The model provider is limiting requests from this server.",
      next: "Wait a minute, then try again.",
    })
  })

  it("gives codes that share a meaning the same text", () => {
    expect(failureText("lease_expired")).toEqual(failureText("crashed"))
    expect(failureText("check_failed")?.meaning).toBe(
      "The agent could not get its queries past the checks."
    )
  })

  it("explains a run that ended without a finding", () => {
    expect(failureText("no_finding")?.meaning).toBe(
      "The agent ended without writing a finding."
    )
  })

  it("explains a run that reached the cost limit", () => {
    expect(failureText("budget_exhausted")).toEqual({
      meaning: "The run reached the server's cost limit.",
      next: "Save what was built or continue it, or ask an admin about the limit.",
    })
  })

  it("explains a run that reached the limit of model calls", () => {
    expect(failureText("model_call_limit")).toEqual({
      meaning: "The run reached the server's limit of model calls.",
      next: "Save what was built or continue it, or ask an admin about the limit.",
    })
    expect(failureText("model_call_limit", false)?.next).toBe(
      "Ask an admin about the limit, or try again."
    )
  })

  it("does not offer a build that is gone", () => {
    expect(failureText("canceled", false)?.next).toBe("Try again.")
    expect(failureText("canceled")?.next).toBe(
      "Save what was built, continue it, or try again."
    )
    expect(failureText("rate_limited", false)).toEqual(
      failureText("rate_limited")
    )
  })

  it("explains a run that read data only Admins can read", () => {
    const text = failureText("restricted_answer")
    expect(text?.meaning).toContain("read data only Admins can read")
    expect(text?.next).not.toContain("name the metric")
  })

  it("explains a run no outside agent took", () => {
    expect(failureText("agent_unavailable")).toEqual({
      meaning: "No outside agent took this run within 10 minutes.",
      next: "Check that the agent is connected and asking for work, then try again.",
    })
  })

  it("explains a run an outside agent could not finish", () => {
    expect(failureText("agent_failed")).toEqual({
      meaning: "The outside agent said it could not finish the run.",
      next: "Read its message, then try again.",
    })
  })

  it.each([null, "internal", "toString", "something_new"])(
    "returns null for %s so the server sentence shows",
    (code) => {
      expect(failureText(code)).toBeNull()
    }
  )
})

describe("the bench failures", () => {
  it("explains an investigation stopped at its ceiling without sending people to an admin", () => {
    const text = failureText("call_ceiling")
    expect(text?.next).toBe(
      "Continue it with more calls, or ask a narrower question."
    )
    expect(text?.next).not.toMatch(/admin/)
  })

  it("explains the daily spend limit", () => {
    expect(failureText("daily_spend_limit")?.meaning).toMatch(
      /daily spend limit/
    )
  })

  it("explains a read refused for the chat's scope", () => {
    expect(stepRefusalText("out_of_scope_datasource: datasource loki")).toMatch(
      /outside the scope of this chat/
    )
    expect(stepRefusalText("query_range")).toBeNull()
  })

  it("reads a failed step's code before its text", () => {
    expect(
      stepRefusalText({
        message: "query_range",
        code: "out_of_scope_datasource",
      })
    ).toMatch(/outside the scope of this chat/)
    expect(
      stepRefusalText({
        message: "out_of_scope_datasource in the text",
        code: "invalid_request",
      })
    ).toBeNull()
    expect(
      stepRefusalText({ message: "out_of_scope_datasource: datasource loki" })
    ).toMatch(/outside the scope of this chat/)
  })

  it("explains a daily spend that could not be read", () => {
    expect(failureText("daily_spend_unread")?.meaning).toMatch(
      /could not read today's agent spend/
    )
  })

  it("links only an Admin to the agent settings on the daily spend limit", () => {
    expect(failureAdminLink("daily_spend_limit", true)).toEqual({
      label: "Open settings",
      to: "/settings",
      hash: "server",
    })
    expect(failureAdminLink("daily_spend_limit", false)).toBeNull()
    expect(failureAdminLink("daily_spend_unread", true)).toBeNull()
    expect(failureAdminLink(null, true)).toBeNull()
  })
})
