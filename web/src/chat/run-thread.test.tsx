import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { ObserveRequest } from "@/observe/queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import { appProblem, renderApp } from "@/test/app-router"

import { placeOfRun } from "./run-thread"

function run(patch: Partially<ObserveRequest>) {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    chat_id: "c1",
    message_id: null,
    thread_id: null,
    ...patch,
  })
}

describe("placeOfRun", () => {
  it("opens the thread a run works in", () => {
    expect(placeOfRun(run({ message_id: "m1", thread_id: "m1" }))).toEqual({
      kind: "thread",
      chatId: "c1",
      threadId: "m1",
    })
  })

  it("opens an inline answer's message in the chat", () => {
    expect(placeOfRun(run({ message_id: "m2" }))).toEqual({
      kind: "message",
      chatId: "c1",
      messageId: "m2",
    })
  })

  it("opens the chat when the run names no message", () => {
    expect(placeOfRun(run({}))).toEqual({ kind: "chat", chatId: "c1" })
  })

  it("takes the run's own id as the chat when it has none", () => {
    expect(placeOfRun(run({ id: "r5", chat_id: null }))).toEqual({
      kind: "chat",
      chatId: "r5",
    })
  })
})

describe("the /c/$requestId redirect", () => {
  it("opens the thread the run works in", async () => {
    const app = renderApp("/c/r1", {
      routes: {
        "GET /observe/r1": {
          request: run({ message_id: "m1", thread_id: "m1" }),
        },
      },
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1/t/m1")
    )
  })

  it("opens the chat with an inline answer picked out", async () => {
    const app = renderApp("/c/r1", {
      routes: { "GET /observe/r1": { request: run({ message_id: "m2" }) } },
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1")
    )
    expect(app.router.state.location.search).toEqual({ message: "m2" })
  })

  it("opens the chat when the run names no message", async () => {
    const app = renderApp("/c/r1", {
      routes: { "GET /observe/r1": { request: run({}) } },
    })
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/chats/c1")
    )
    expect(app.router.state.location.search).toEqual({})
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
