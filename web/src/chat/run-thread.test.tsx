import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { appProblem, renderApp } from "@/test/app-router"
import { chatMessage, chatMessages } from "@/test/chat-messages"

import { placeOfRun } from "./run-thread"

function rooted(id: string, runId: string) {
  return chatMessage({
    id,
    thread: {
      replies: 1,
      last_reply_at: null,
      resolved_at: null,
      digest: fixture(componentSchemas.ThreadDigest, {
        v: 1,
        root: "Why?",
        run: { id: runId, state: "succeeded", result_kind: "answer" },
      }),
    },
  })
}

function inline(id: string, runId: string) {
  return chatMessage({
    id,
    kind: "run",
    run: { id: runId, kind: "ask", state: "succeeded" },
  })
}

describe("placeOfRun", () => {
  const messages = [
    rooted("m1", "r1"),
    inline("m2", "r2"),
    chatMessage({ id: "m3" }),
  ]

  it("finds the thread a run answers in", () => {
    expect(placeOfRun("c1", "r1", messages)).toEqual({
      kind: "thread",
      chatId: "c1",
      threadId: "m1",
    })
  })

  it("finds an inline answer at the top of the chat", () => {
    expect(placeOfRun("c1", "r2", messages)).toEqual({
      kind: "message",
      chatId: "c1",
      messageId: "m2",
    })
  })

  it("finds the thread of an inline run that has replies", () => {
    const replied = chatMessage({
      id: "m4",
      kind: "run",
      run: { id: "r4", kind: "ask", state: "succeeded" },
      thread: {
        replies: 2,
        last_reply_at: null,
        resolved_at: null,
        digest: null,
      },
    })
    expect(placeOfRun("c1", "r4", [replied])).toEqual({
      kind: "thread",
      chatId: "c1",
      threadId: "m4",
    })
  })

  it("finds nothing for a run the messages do not name", () => {
    expect(placeOfRun("c1", "r9", messages)).toBeNull()
  })
})

describe("the /c/$requestId redirect", () => {
  function routes(
    runId: string,
    messages: ReturnType<typeof chatMessage>[],
    extra: Record<string, unknown> = {}
  ) {
    return {
      [`GET /observe/${runId}`]: {
        request: fixture(componentSchemas.AgentRequest, {
          id: runId,
          chat_id: "c1",
        }),
      },
      "GET /chats/c1/messages": chatMessages(messages),
      ...extra,
    }
  }

  it("opens the thread the run answers in", async () => {
    const app = renderApp("/c/r1", {
      routes: routes("r1", [rooted("m1", "r1")]),
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1/t/m1")
    )
  })

  it("opens the chat with an inline answer picked out", async () => {
    const app = renderApp("/c/r2", {
      routes: routes("r2", [inline("m2", "r2")]),
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1")
    )
    expect(app.router.state.location.search).toEqual({ message: "m2" })
  })

  it("opens the chat when no message names the run", async () => {
    const app = renderApp("/c/r3", { routes: routes("r3", []) })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1")
    )
    expect(app.router.state.location.search).toEqual({})
  })

  it("falls back to the chat when the messages cannot be read", async () => {
    const app = renderApp("/c/r3", {
      routes: routes("r3", [], {
        "GET /chats/c1/messages": appProblem(500, "internal"),
      }),
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1")
    )
  })

  it("takes the run's own id as the chat when it has none", async () => {
    const app = renderApp("/c/r5", {
      routes: {
        "GET /observe/r5": {
          request: fixture(componentSchemas.AgentRequest, {
            id: "r5",
            chat_id: null,
          }),
        },
        "GET /chats/r5/messages": chatMessages([], { chat_id: "r5" }),
      },
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/r5")
    )
  })

  it("explains a run the viewer cannot open", async () => {
    renderApp("/c/r7", {
      routes: { "GET /observe/r7": appProblem(404, "not_found") },
    })
    expect(
      await screen.findByRole("heading", { name: "You can't open this chat" })
    ).toBeVisible()
  })
})
