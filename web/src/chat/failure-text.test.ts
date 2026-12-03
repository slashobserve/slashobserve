import { describe, expect, it } from "vitest"

import {
  failureAdminLink,
  failureSentence,
  failureText,
  stepRefusalText,
  type FailureFacts,
} from "./failure-text"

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

  it("explains a queued follow-up refused at a cap", () => {
    expect(failureText("too_many_requests")?.meaning).toContain(
      "queued follow-up did not start"
    )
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
      /daily agent spend limit/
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

const facts: FailureFacts = {
  code: "rate_limited",
  steps: null,
  lastStepFailed: false,
  keepsEvidence: false,
  buildLeft: false,
  admin: false,
  ceiling: null,
}

describe("failureSentence", () => {
  it("says at which step the model failed", () => {
    expect(failureSentence({ ...facts, steps: 4 })).toEqual({
      where:
        "The model returned an error at step 5 (rate limited by the provider).",
      next: "Wait a minute, then try again.",
    })
    expect(
      failureSentence({ ...facts, steps: 4, lastStepFailed: true })?.where
    ).toBe(
      "The model returned an error at step 4 (rate limited by the provider)."
    )
    expect(failureSentence(facts)?.where).toBe(
      "The model provider is limiting requests from this server."
    )
  })

  it("says the evidence is kept when the run can go on from it", () => {
    expect(
      failureSentence({
        ...facts,
        code: "provider_error",
        steps: 3,
        keepsEvidence: true,
      })
    ).toEqual({
      where:
        "The model returned an error at step 4 (the provider answered with an error).",
      next: "Evidence so far is kept.",
    })
  })

  it("names the last step before the agent stopped", () => {
    expect(
      failureSentence({ ...facts, code: "no_progress", steps: 12 })?.where
    ).toBe("The agent stopped making progress after step 12.")
    expect(
      failureSentence({ ...facts, code: "requester_forbidden", steps: 12 })
        ?.where
    ).toBe("You no longer have access to this dashboard.")
  })

  it("names the ceiling, the stage, the open hypotheses and the evidence kept", () => {
    expect(
      failureSentence({
        ...facts,
        code: "call_ceiling",
        ceiling: { calls: 30, stage: "test", open: ["H1"], evidence: 4 },
      })
    ).toEqual({
      where:
        "Stopped at the 30-call ceiling in Test. H1 is still open; 4 pieces of evidence are kept.",
      next: "",
    })
    expect(
      failureSentence({
        ...facts,
        code: "call_ceiling",
        ceiling: { calls: 30, stage: null, open: ["H1", "H3"], evidence: 1 },
      })?.where
    ).toBe(
      "Stopped at the 30-call ceiling. H1 and H3 are still open; 1 piece of evidence is kept."
    )
    expect(failureSentence({ ...facts, code: "call_ceiling" })?.where).toBe(
      "Stopped at its call ceiling. Its evidence and hypotheses are kept."
    )
  })

  it("sends an Admin to Settings for the daily spend limit", () => {
    expect(
      failureSentence({ ...facts, code: "daily_spend_limit", admin: true })
        ?.where
    ).toBe(
      "The workspace reached its daily agent spend limit. An admin can raise it in Settings."
    )
    expect(
      failureSentence({ ...facts, code: "daily_spend_limit" })?.where
    ).toMatch(/or try again after midnight UTC\.$/)
  })

  it("names the daily spend limit to an Admin when the server gives it", () => {
    expect(
      failureSentence({
        ...facts,
        code: "daily_spend_limit",
        admin: true,
        spendLimitUsd: 20,
      })?.where
    ).toBe(
      "The workspace reached its daily agent spend limit ($20.00). An admin can raise it in Settings."
    )
    expect(
      failureSentence({
        ...facts,
        code: "daily_spend_limit",
        spendLimitUsd: 20,
      })?.where
    ).not.toMatch(/\$/)
  })

  it("leaves an unknown code to the server's sentence", () => {
    expect(failureSentence({ ...facts, code: "something_new" })).toBeNull()
    expect(failureSentence({ ...facts, code: null })).toBeNull()
  })
})
