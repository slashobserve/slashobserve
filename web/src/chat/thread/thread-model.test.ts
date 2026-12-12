import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { chatMessage } from "@/test/chat-messages"
import type { ObserveRequest } from "@/observe/queries"

import {
  queuedFollowUpFor,
  queuedLineText,
  replyRunStatus,
  runAtText,
  runCardMeta,
  tabCounts,
  threadActions,
  threadStatusLine,
  threadTitle,
  threadWorking,
} from "./thread-model"

function request(patch: Partial<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    state: "succeeded",
    kind: "investigate",
    started_at: "2026-12-09T13:41:00Z",
    finished_at: "2026-12-09T13:43:10Z",
    steps: [],
    usage: null,
    allowed_actions: [],
    can_cancel: false,
    finding: null,
    model: null,
    effort: null,
    ...patch,
  })
}

function root(resolvedAt: string | null = null) {
  return chatMessage({
    id: "m1",
    created_at: "2026-12-09T13:41:00Z",
    run: { id: "r1", kind: "investigate", state: "succeeded" },
    thread: {
      replies: 2,
      last_reply_at: null,
      resolved_at: resolvedAt,
      digest: {
        v: 1,
        root: "Why did checkout 5xx jump?",
        run: { id: "r1", state: "succeeded", result_kind: "answer" },
        answer: { title: "payment timed out after its deploy" },
      },
    },
  })
}

describe("thread model", () => {
  it("names the run time, kind and outcome in the status line", () => {
    const line = threadStatusLine(root(), request())
    expect(line).toMatch(/^Run at \d\d:\d\d · Investigation · Finding$/)
    expect(runAtText(root(), request())).toMatch(/^Run at \d\d:\d\d$/)
  })

  it("shows the step instead of the outcome while the run works", () => {
    const working = request({
      state: "running",
      steps: [],
      usage: fixture(componentSchemas.AgentUsage, { call_limit: 8 }),
    })
    expect(threadStatusLine(root(), working)).toMatch(
      /· Investigation · step 0 of about 8$/
    )
    expect(threadWorking(working)).toBe(true)
    expect(threadWorking(request())).toBe(false)
  })

  it("titles the thread by its answer", () => {
    expect(threadTitle(root())).toBe("payment timed out after its deploy")
  })

  it("summarises a finished run's steps, time, cost and model", () => {
    const done = request({
      steps: [
        fixture(componentSchemas.AgentStep, { status: "ok" }),
        fixture(componentSchemas.AgentStep, { status: "ok" }),
      ],
      usage: fixture(componentSchemas.AgentUsage, { cost_usd: 0.384 }),
      model: "Sonnet 5.5",
      effort: "High",
    })
    expect(runCardMeta(done)).toBe(
      "2 steps · 2 min 10 s · $0.38 · Sonnet 5.5, High"
    )
  })

  it("offers Stop while running and Resolve and Re-run when done", () => {
    const working = request({ state: "running", can_cancel: true })
    expect(threadActions(root(), working)).toEqual({
      stop: true,
      resolve: false,
      reopen: false,
      rerun: false,
    })
    const done = request({ allowed_actions: ["rerun"] })
    expect(threadActions(root(), done)).toEqual({
      stop: false,
      resolve: true,
      reopen: false,
      rerun: true,
    })
    expect(threadActions(root("2026-12-09T14:00:00Z"), done).reopen).toBe(true)
    expect(threadActions(root(), done).resolve).toBe(true)
  })

  it("counts the replies and the evidence", () => {
    expect(tabCounts(2, request())).toEqual({
      thread: 2,
      steps: 0,
      evidence: 0,
    })
    expect(queuedLineText).toBe("Queued: starts when this step ends")
  })

  it("shows a queued follow-up only for the run that was working when it was sent", () => {
    const followUp = { prompt: "Also check cart", at: "2026-12-09T13:50:00Z" }
    const working = request({ state: "running", finished_at: null })
    expect(queuedFollowUpFor(followUp, working)).toEqual(followUp)
    expect(queuedFollowUpFor(followUp, request())).toBeNull()
    expect(queuedFollowUpFor(null, working)).toBeNull()
    expect(
      queuedFollowUpFor(
        followUp,
        request({
          state: "running",
          finished_at: null,
          started_at: "2026-12-09T14:10:00Z",
        })
      )
    ).toBeNull()
  })

  it("reads a reply's run status when it still waits or works", () => {
    expect(replyRunStatus({ run: { status: "queued" } })).toBe("queued")
    expect(replyRunStatus({ run: { status: "running" } })).toBe("running")
    expect(replyRunStatus({ run: { status: "succeeded" } })).toBeNull()
    expect(replyRunStatus({ run: null })).toBeNull()
    expect(replyRunStatus({})).toBeNull()
  })
})
