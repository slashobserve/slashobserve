import { screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { chatMessage, chatMessages } from "@/test/chat-messages"
import {
  ActionsHost,
  LeadHost,
  fakeApi,
  renderSignedIn,
} from "@/test/signed-in"

import { AgentRunRoute } from "./agent-run-route"

function savedAgent(chatId: string | null) {
  return fixture(componentSchemas.SavedAgent, {
    id: "a1",
    name: "Checkout watcher",
    owner: { kind: "user", id: "u1", name: "Ada Lovelace" },
    tell: {
      users: [{ id: "u2", name: "Grace" }],
      teams: [{ id: "t1", name: "Payments" }],
    },
    chat_id: chatId,
    model: null,
    effort: null,
    a2a: null,
    runs: null,
  })
}

function routes(chatId: string | null) {
  return {
    "GET /agent": fixture(componentSchemas.AgentInfo, {
      available: true,
      model: "m1",
      effort: null,
    }),
    "GET /saved-agents/a1": savedAgent(chatId),
    "GET /saved-agents/a1/threads": {
      threads: [
        {
          kind: "thread",
          thread_id: "m1",
          firing_id: null,
          root_kind: "wake",
          at: "2026-12-09T13:41:00Z",
          text: "5xx rate above 2% for 5 minutes",
          by: null,
          trigger_id: null,
          trigger_kind: "rule",
          reason: null,
          reason_text: null,
          run: null,
          finding: null,
          replies: 0,
          question: null,
        },
      ],
      next_cursor: null,
    },
    "GET /chats/c1/messages": chatMessages([
      chatMessage({ id: "m1", body: "Deploy woke it" }),
    ]),
    "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
      chat: fixture(componentSchemas.Chat, {
        id: "c1",
        title: "Checkout watcher",
        queued_turn: null,
      }),
      turns: [],
    }),
    "GET /threads/m1/messages": fixture(componentSchemas.ThreadPage, {
      threads: [],
      messages: [],
      next_cursor: null,
      can_comment: true,
    }),
  }
}

describe("a run of a saved agent", () => {
  it("opens in the centre with the wake card and a way back to the agent", async () => {
    fakeApi(routes("c1"))
    await renderSignedIn(
      <LeadHost>
        <ActionsHost>
          <AgentRunRoute savedAgentId="a1" threadId="m1" />
        </ActionsHost>
      </LeadHost>
    )
    expect(
      await screen.findByRole("link", { name: "Back to Checkout watcher" })
    ).toHaveAttribute("href", "/agents/saved/a1")
    expect(
      await screen.findByText("5xx rate above 2% for 5 minutes")
    ).toBeVisible()
    expect(screen.getByText("Ada Lovelace")).toBeVisible()
    expect(screen.getByText("Told Grace, Payments")).toBeVisible()
  })

  it("says so when the agent has no chat", async () => {
    fakeApi(routes(null))
    await renderSignedIn(<AgentRunRoute savedAgentId="a1" threadId="m1" />)
    expect(await screen.findByText("Thread not found")).toBeVisible()
  })
})
