import { describe, expect, it } from "vitest"

import cases from "../../../harness/test/fixtures/route/cases.json"
import shared from "../../../spec/route/words.json?raw"

import { runKinds } from "./composer-kind"
import { classify, inferredKind, words, type Task } from "./run-kind-guess"

describe("the composer routes a question as the harness does", () => {
  it("reads the word lists the harness classifier reads", () => {
    expect(words).toEqual(JSON.parse(shared))
  })

  it.each(cases.classify.map((c) => [c.text, c.want] as const))(
    "%j is %j",
    (text, want) => {
      expect(classify({ types: cases.types, text })).toBe(want as Task)
    }
  )

  it.each(cases.shape.map((c) => [c.name, c] as const))("%s", (_, c) => {
    expect(classify(c.question)).toBe(c.want as Task)
  })
})

describe("the inferred run kind", () => {
  it.each([
    ["why did 5xx rise after 13:40", false, "investigate"],
    ["what caused the checkout outage", false, "investigate"],
    ["what is the p99 latency of checkout", false, null],
    ["remove the cpu panel please", true, "revise"],
    ["remove the cpu panel please", false, null],
    ["why is it down", true, "investigate"],
    ["why slow", false, null],
    ["explain this dashboard to me", true, null],
    ["could you add a panel for errors", true, "revise"],
    ["explain the change in error rate", true, null],
    ["how many errors since the update", true, null],
    ["what does the add to cart panel show", true, null],
    ["why is this panel empty", true, "investigate"],
  ] as const)("%j on a dashboard %j is %j", (text, dashboard, want) => {
    expect(inferredKind({ text, dashboard, allowed: runKinds })).toBe(want)
  })

  it("never infers a kind the place does not offer", () => {
    expect(
      inferredKind({
        text: "why did checkout break",
        dashboard: false,
        allowed: ["ask"],
      })
    ).toBeNull()
    expect(
      inferredKind({
        text: "change the cpu panel colour",
        dashboard: true,
        allowed: ["ask", "investigate"],
      })
    ).toBeNull()
  })
})
