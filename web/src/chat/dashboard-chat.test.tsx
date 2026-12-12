import { screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"
import { fakeApi, renderSignedIn } from "@/test/signed-in"

import { DashboardChat } from "./dashboard-chat"
import type { Chat } from "./chats-queries"

vi.mock("./conversation", () => ({
  Conversation: () => <div>The conversation</div>,
}))

function chat(patch: Partially<Chat>): Chat {
  return fixture(componentSchemas.Chat, {
    title: "Why is it slow",
    visibility: "private",
    subject: { kind: "dashboard", id: "d1" },
    dashboard_id: "d1",
    dashboard_title: "Checkout",
    last_turn_at: "2026-11-25T09:05:00Z",
    owner: { kind: "user", name: "Grace" },
    read_only: false,
    ...patch,
  })
}

function serve(chats: Chat[]) {
  const [first] = chats
  fakeApi({
    "GET /chats": fixture(componentSchemas.ChatList, {
      chats,
      next_cursor: null,
      total_count: chats.length,
    }),
    ...(first === undefined
      ? {}
      : {
          [`GET /chats/${first.id}`]: { chat: first, turns: [] },
        }),
  })
}

function renderChat(onOpenChat = vi.fn()) {
  return renderSignedIn(
    <DashboardChat
      dashboardId="d1"
      dashboardTitle="Checkout"
      chatId="c1"
      onOpenChat={onOpenChat}
    />
  )
}

describe("DashboardChat", () => {
  it("says who reads the chat in a chip beside a New chat button", async () => {
    serve([chat({ id: "c1" })])
    const onOpenChat = vi.fn()
    const { user } = await renderChat(onOpenChat)

    expect(await screen.findByText("The conversation")).toBeVisible()
    expect(screen.getByText("Only you")).toBeVisible()
    expect(screen.queryByText(/Only you and Admins/)).toBeNull()
    expect(screen.queryByRole("combobox", { name: "Chat" })).toBeNull()
    await user.click(screen.getByRole("button", { name: "New chat" }))
    expect(onOpenChat).toHaveBeenCalledWith("new")
  })

  it("opens the latest chat and offers no picker for the others", async () => {
    serve([chat({ id: "c1" }), chat({ id: "c2", title: "Older question" })])
    await renderChat()

    expect(await screen.findByText("The conversation")).toBeVisible()
    expect(screen.queryByRole("combobox")).toBeNull()
    expect(screen.getByRole("button", { name: "New chat" })).toBeEnabled()
  })

  it("names the owner when an Admin reads someone's chat", async () => {
    serve([chat({ id: "c1", read_only: true })])
    await renderChat()

    expect(await screen.findByText("Only Grace")).toBeVisible()
  })
})
