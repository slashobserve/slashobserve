import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"

import {
  changedLine,
  maxDescribeLength,
  requestProblem,
} from "./describe-state"
import {
  createBody,
  extrasOfDraft,
  formOfDraft,
  triggerProblems,
  updateBody,
} from "./form-state"
import { triggerSentence } from "./trigger-text"

const every = {
  kind: "schedule",
  schedule: { interval_seconds: 3600 },
} as const

function draft(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgentDraft, {
    number: 1,
    name: "Hourly",
    instructions: "Check in.",
    datasource_uids: ["prom"],
    folder_ids: ["f1"],
    tools: ["query_range"],
    triggers: [every],
    cost_cap_usd: 0.5,
    monthly_cap_usd: 20,
    changed: [],
    left_out: [],
    ...patch,
  })
}

describe("a draft as a form", () => {
  it("fills the form fields a draft decides and leaves the rest empty", () => {
    expect(formOfDraft(draft())).toEqual({
      name: "Hourly",
      instructions: "Check in.",
      datasources: ["prom"],
      folders: ["f1"],
      tools: ["query_range"],
      tellUsers: [],
      tellTeams: [],
      model: "",
      effort: "",
      budget: "0.5",
      monthlyBudget: "20",
    })
  })

  it("saves through the same body as the form, with the draft's triggers", () => {
    const made = draft()
    expect(createBody(formOfDraft(made), extrasOfDraft(made))).toMatchObject({
      name: "Hourly",
      cost_cap_usd: 0.5,
      monthly_cap_usd: 20,
      triggers: [every],
    })
    expect(
      createBody(formOfDraft(made), extrasOfDraft(made))
    ).not.toHaveProperty("build_new")
    expect(createBody(formOfDraft(made))).not.toHaveProperty("triggers")
    expect(updateBody(formOfDraft(made))).not.toHaveProperty("triggers")
  })

  it("sends the build-new choice of a draft with the create, and never with an update", () => {
    const made = draft({ build_new: true })
    expect(createBody(formOfDraft(made), extrasOfDraft(made))).toMatchObject({
      build_new: true,
    })
    expect(updateBody(formOfDraft(made))).not.toHaveProperty("build_new")
  })

  it("names a rule whose datasource the agent no longer reads", () => {
    const watching = {
      kind: "rule",
      rule: {
        datasource_uid: "prom",
        signal: "error_rate",
        service: "checkout",
        comparison: "above",
        threshold: 2,
        hold_seconds: 300,
      },
    } as const
    expect(triggerProblems([watching, every], ["prom"])).toEqual([null, null])
    expect(triggerProblems([watching], [])).toEqual([null])
    expect(triggerProblems([watching, every], ["loki"])).toEqual([
      "It reads prom, which this agent does not read. Remove it or add that datasource.",
      null,
    ])
  })
})

describe("what a revision says it changed", () => {
  it("is empty for a first draft and names each moved field otherwise", () => {
    expect(changedLine({ changed: [] })).toBe("")
    expect(
      changedLine({ changed: ["instructions", "triggers", "budget"] })
    ).toBe("Changed: brief, triggers, budget")
  })
})

describe("a request to draft", () => {
  it("must say something and fit the server's limit", () => {
    expect(requestProblem("  ")).toBe("Say what the agent should watch first.")
    expect(requestProblem("watch checkout")).toBeNull()
    expect(requestProblem("a".repeat(maxDescribeLength))).toBeNull()
    expect(requestProblem("a".repeat(maxDescribeLength + 1))).toBe(
      `Use at most ${maxDescribeLength} characters.`
    )
  })
})

describe("a trigger that is not saved yet", () => {
  it("reads as the same sentence a saved one does", () => {
    expect(triggerSentence(every, () => "")).toBe("Every hour")
    expect(
      triggerSentence(
        {
          kind: "event",
          event: { types: ["observation.created"], folder_id: "f1" },
        },
        () => "Checkout"
      )
    ).toContain("in Checkout")
  })
})
