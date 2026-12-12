import type { ReactNode } from "react"
import { waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { EmptyStudio } from "@/agents/empty-studio"
import { ChatHome } from "@/chat/chat-home"
import { Conversation } from "@/chat/conversation"
import { AgentAskDock } from "@/studio/agent-chat"
import { fixture } from "@/test/api-fixtures"
import { fakeApi, renderSignedIn } from "@/test/signed-in"

const agent = fixture(componentSchemas.AgentInfo, {
  available: true,
  model: "m1",
  models: ["m1"],
  effort: null,
})

const answered = fixture(componentSchemas.AgentRequest, {
  id: "r9",
  chat_id: null,
  status: "succeeded",
  state: "succeeded",
  result_kind: "answer",
  read_only: false,
  redacted: false,
})

function dockClass(): Promise<string> {
  return waitFor(() => {
    const dock = document.querySelector("[data-slot=composer-dock]")
    expect(dock).not.toBeNull()
    return dock?.getAttribute("class") ?? ""
  })
}

async function dockOf(ui: ReactNode, url: string): Promise<string> {
  fakeApi({
    "GET /agent": agent,
    "GET /observe/r9": { request: answered },
  })
  const view = await renderSignedIn(ui, { url })
  const classes = await dockClass()
  view.unmount()
  return classes
}

describe("the docked composer", () => {
  it("is the same 820px column on Home, a chat, an agent's page and empty Agent Studio", async () => {
    const home = await dockOf(<ChatHome />, "/")
    const chat = await dockOf(
      <Conversation requestId="r9" layout="page" />,
      "/c/r9"
    )
    const agentPage = await dockOf(
      <AgentAskDock
        chatId="c1"
        agentName="Checkout watcher"
        answersQuestions
      />,
      "/agents/a1"
    )
    const studio = await dockOf(<EmptyStudio agents={[]} />, "/agents")

    expect(home).toContain("max-w-[820px]")
    expect(home).toContain("self-center")
    expect(home).toContain("pb-5")
    expect(chat).toBe(home)
    expect(agentPage).toBe(home)
    expect(studio).toBe(home)
  })
})
