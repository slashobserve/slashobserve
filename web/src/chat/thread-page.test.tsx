import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"
import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { chatMessage, chatMessages } from "@/test/chat-messages"
import { fakeApi, problem, renderSignedIn } from "@/test/signed-in"

import { ThreadPage } from "./thread-page"

type Reaction = components["schemas"]["Reaction"]

function rooted() {
  return chatMessage({
    id: "m1",
    body: "Why is checkout slow?",
    thread: {
      replies: 1,
      last_reply_at: null,
      resolved_at: null,
      digest: fixture(componentSchemas.ThreadDigest, {
        v: 1,
        root: "Why is checkout slow?",
      }),
    },
  })
}

function reply() {
  return fixture(componentSchemas.Message, {
    id: "m2",
    thread_id: "m1",
    is_root: false,
    body: "It started with the deploy",
    created_at: "2026-11-25T14:03:00Z",
    can_edit: false,
    can_delete: false,
    mentions: [],
  })
}

describe("ThreadPage", () => {
  it("shows the root message and its replies", async () => {
    fakeApi({
      "GET /chats/c1/messages": chatMessages([rooted()]),
      "GET /threads/m1/messages": fixture(componentSchemas.ThreadPage, {
        threads: [],
        messages: [reply()],
        next_cursor: null,
        can_comment: false,
      }),
    })
    await renderSignedIn(<ThreadPage chatId="c1" threadId="m1" />)
    expect(await screen.findByText("It started with the deploy")).toBeVisible()
    expect(screen.getAllByText("Why is checkout slow?").length).toBeGreaterThan(
      0
    )
    expect(
      screen.getByRole("link", { name: "Back to the chat" })
    ).toHaveAttribute("href", "/chats/c1")
  })

  it("reacts to a reply", async () => {
    const thumbs = encodeURIComponent("👍")
    let reactions: Reaction[] = []
    const api = fakeApi({
      "GET /chats/c1/messages": chatMessages([rooted()]),
      "GET /threads/m1/messages": () =>
        fixture(componentSchemas.ThreadPage, {
          threads: [],
          messages: [{ ...reply(), reactions }],
          next_cursor: null,
          can_comment: false,
        }),
      [`PUT /messages/m2/reactions/${thumbs}`]: () => {
        reactions = [
          {
            emoji: "👍",
            count: 1,
            mine: true,
            actors: [{ kind: "person", id: "u1", name: "Ada" }],
          },
        ]
        return { message_id: "m2", reactions }
      },
    })
    const { user } = await renderSignedIn(
      <ThreadPage chatId="c1" threadId="m1" />
    )
    await screen.findByText("It started with the deploy")
    await user.click(screen.getByRole("button", { name: "Add a reaction" }))
    await user.click(
      await screen.findByRole("button", { name: "React with 👍" })
    )
    expect(
      await screen.findByRole("button", { name: "1 reacted 👍, Ada" })
    ).toHaveAttribute("aria-pressed", "true")
    expect(api.sent("PUT", `/messages/m2/reactions/${thumbs}`)).toHaveLength(1)
  })

  it("still shows the root of a private thread that cannot be read as replies", async () => {
    fakeApi({
      "GET /chats/c1/messages": chatMessages([rooted()]),
      "GET /threads/m1/messages": problem(404, "not_found"),
    })
    await renderSignedIn(<ThreadPage chatId="c1" threadId="m1" />)
    expect(
      (await screen.findAllByText("Why is checkout slow?")).length
    ).toBeGreaterThan(0)
    await waitFor(() =>
      expect(screen.queryByText("Could not load the replies")).toBeNull()
    )
  })

  it("says so when the thread is not in the chat", async () => {
    fakeApi({
      "GET /chats/c1/messages": chatMessages([chatMessage({ id: "other" })]),
      "GET /threads/m9/messages": problem(404, "not_found"),
    })
    await renderSignedIn(<ThreadPage chatId="c1" threadId="m9" />)
    expect(await screen.findByText("Thread not found")).toBeVisible()
  })

  it("offers a retry when the replies fail to load", async () => {
    fakeApi({
      "GET /chats/c1/messages": chatMessages([rooted()]),
      "GET /threads/m1/messages": problem(500, "internal", "no replies"),
    })
    await renderSignedIn(<ThreadPage chatId="c1" threadId="m1" />)
    expect(await screen.findByText("Could not load the replies")).toBeVisible()
  })
})
