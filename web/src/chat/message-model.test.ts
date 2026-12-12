import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"
import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"
import { chatMessage } from "@/test/chat-messages"

import {
  bodyParts,
  clockTime,
  digestMood,
  digestTitle,
  durationText,
  messageKind,
  outcomeWord,
  repliesText,
  runKindWord,
  startedText,
  stepLine,
} from "./message-model"

type ContextRef = components["schemas"]["ContextRef"]

function digest(patch: Partially<components["schemas"]["ThreadDigest"]> = {}) {
  return fixture(componentSchemas.ThreadDigest, {
    v: 1,
    root: "Why is checkout slow?",
    ...patch,
  })
}

function withRun(state: string, resultKind: string) {
  return digest({ run: { id: "r1", state, result_kind: resultKind } })
}

function ref(name: string, kind: ContextRef["kind"] = "service") {
  return fixture(componentSchemas.ContextRef, {
    kind,
    id: name,
    parent_id: null,
    name,
    from: null,
    to: null,
  })
}

describe("runKindWord", () => {
  it.each([
    ["investigate", "Investigation"],
    ["revise", "Revise"],
    ["ask", "Ask"],
    ["build", "Build"],
    ["other", null],
    [undefined, null],
  ])("names %s as %s", (kind, word) => {
    expect(runKindWord(kind)).toBe(word)
  })
})

describe("digestMood and outcomeWord", () => {
  it.each([
    ["queued", "answer", "working", null],
    ["running", "answer", "working", null],
    ["canceling", "answer", "working", null],
    ["input_required", "answer", "working", null],
    ["failed", "none", "failed", "Failed"],
    ["canceled", "none", "failed", "Stopped"],
    ["succeeded", "answer", "done", "Finding"],
    ["succeeded", "observation", "done", "Finding"],
    ["succeeded", "proposal", "proposal", "Proposal ready"],
    ["succeeded", "version", "done", "Saved"],
    ["succeeded", "partial_version", "done", "Saved"],
    ["succeeded", "suggestion", "done", "Suggestion"],
    ["succeeded", "none", "done", "Done"],
  ])("reads a %s run ending in %s as %s", (state, kind, mood, word) => {
    const shown = withRun(state, kind)
    expect(digestMood(shown)).toBe(mood)
    expect(outcomeWord(shown)).toBe(word)
  })

  it("reads a digest with no run by its proposal", () => {
    expect(digestMood(null)).toBe("idle")
    expect(digestMood(digest())).toBe("idle")
    expect(digestMood(digest({ proposal: { title: "Add a panel" } }))).toBe(
      "proposal"
    )
    expect(outcomeWord(digest())).toBeNull()
    expect(outcomeWord(null)).toBeNull()
  })

  it("reads a finished run with a proposal as a proposal", () => {
    const shown = digest({
      run: { id: "r1", state: "succeeded", result_kind: "answer" },
      proposal: { title: "Add a panel" },
    })
    expect(digestMood(shown)).toBe("proposal")
  })
})

describe("stepLine", () => {
  it("adds the call limit when the run has one", () => {
    expect(stepLine(3, 12)).toBe("step 3 of about 12")
    expect(stepLine(3, undefined)).toBe("step 3")
  })
})

describe("startedText", () => {
  const now = Date.parse("2026-11-25T14:01:00Z")

  it("says how long ago the run started", () => {
    expect(startedText("2026-11-25T14:00:00Z", now)).toBe("Started 1 min ago")
    expect(startedText("2026-11-25T14:00:50Z", now)).toBe("Started 10 s ago")
  })

  it("says just now for a run that started this moment", () => {
    expect(startedText("2026-11-25T14:00:58Z", now)).toBe("Started just now")
  })

  it("says nothing before the run has started", () => {
    expect(startedText(null, now)).toBeNull()
  })
})

describe("durationText", () => {
  it.each([
    ["2026-11-25T14:00:00Z", "2026-11-25T14:00:42Z", "42 s"],
    ["2026-11-25T14:00:00Z", "2026-11-25T14:02:10Z", "2 min 10 s"],
    ["2026-11-25T14:00:00Z", "2026-11-25T14:03:00Z", "3 min"],
    ["2026-11-25T14:00:00Z", "2026-11-25T16:05:00Z", "2h 5m"],
    ["2026-11-25T14:00:00Z", null, null],
    [null, "2026-11-25T14:00:00Z", null],
  ])("measures %s to %s as %s", (from, to, text) => {
    expect(durationText(from, to)).toBe(text)
  })
})

describe("repliesText", () => {
  const now = Date.parse("2026-11-25T14:10:00Z")

  it("counts the replies and says when the last came", () => {
    expect(repliesText(0, null, now)).toBe("no replies")
    expect(repliesText(1, null, now)).toBe("1 reply")
    expect(repliesText(3, "2026-11-25T14:08:00Z", now)).toBe(
      "3 replies · last 2 min ago"
    )
  })
})

describe("digestTitle", () => {
  it("prefers the answer, then the proposal, then the root", () => {
    const answered = chatMessage({
      thread: {
        replies: 0,
        last_reply_at: null,
        resolved_at: null,
        queued_turn: null,
        digest: digest({
          answer: { title: "Deploy raised latency" },
          proposal: { title: "Add a panel" },
        }),
      },
    })
    expect(digestTitle(answered)).toBe("Deploy raised latency")
    const proposed = chatMessage({
      thread: {
        replies: 0,
        last_reply_at: null,
        resolved_at: null,
        queued_turn: null,
        digest: digest({ proposal: { title: "Add a panel" } }),
      },
    })
    expect(digestTitle(proposed)).toBe("Add a panel")
    const rooted = chatMessage({
      thread: {
        replies: 0,
        last_reply_at: null,
        resolved_at: null,
        queued_turn: null,
        digest: digest(),
      },
    })
    expect(digestTitle(rooted)).toBe("Why is checkout slow?")
    expect(digestTitle(chatMessage({ body: "Plain" }))).toBe("Plain")
  })
})

describe("bodyParts", () => {
  it("puts each reference where its name sits in the body", () => {
    const { parts, unplaced } = bodyParts("Is payments slower than cart?", [
      ref("cart"),
      ref("payments"),
    ])
    expect(unplaced).toEqual([])
    expect(parts.map((part) => [part.kind, part.text])).toEqual([
      ["text", "Is "],
      ["ref", "payments"],
      ["text", " slower than "],
      ["ref", "cart"],
      ["text", "?"],
    ])
  })

  it("leaves a reference the body never names, and time ranges, unplaced", () => {
    const missing = ref("checkout")
    const range = ref("last hour", "time_range")
    const { parts, unplaced } = bodyParts("Is it slow?", [missing, range])
    expect(parts).toEqual([{ kind: "text", text: "Is it slow?" }])
    expect(unplaced).toHaveLength(2)
    expect(unplaced).toContain(missing)
    expect(unplaced).toContain(range)
  })

  it("places a name only once when names overlap", () => {
    const { parts, unplaced } = bodyParts("The cart service", [
      ref("cart"),
      ref("cart service"),
    ])
    expect(parts.filter((part) => part.kind === "ref")).toHaveLength(1)
    expect(unplaced).toHaveLength(1)
  })
})

describe("messageKind and clockTime", () => {
  it("shows a run message as an answer", () => {
    expect(
      messageKind(
        chatMessage({
          kind: "run",
          run: { id: "r1", kind: "ask", state: "succeeded" },
        })
      )
    ).toBe("answer")
    expect(messageKind(chatMessage())).toBe("message")
    expect(messageKind(chatMessage({ kind: "run", run: null }))).toBe("message")
  })

  it("reads a time of day and ignores a bad stamp", () => {
    expect(clockTime("2026-11-25T14:00:00Z")).toMatch(/^\d\d:\d\d$/)
    expect(clockTime("nope")).toBe("")
  })
})
