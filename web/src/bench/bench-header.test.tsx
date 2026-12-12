import { useState } from "react"
import { screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { useHistoryPanel } from "@/chat/history-store"
import { PhoneHeaderHostContext } from "@/shell/phone-header"
import { fixture } from "@/test/api-fixtures"
import { fakeApi, renderSignedIn } from "@/test/signed-in"

import { ChatBenchHeader } from "./bench-header"

function screenWidth(width: number) {
  const real = window.matchMedia.bind(window)
  vi.spyOn(window, "matchMedia").mockImplementation((query) => {
    const max = /max-width:\s*(\d+)px/.exec(query)
    return Object.defineProperty(real(query), "matches", {
      value: max === null ? false : width <= Number(max[1]),
    })
  })
}

function PhoneHost() {
  const [host, setHost] = useState<HTMLElement | null>(null)
  return (
    <PhoneHeaderHostContext value={host}>
      <div ref={setHost} />
      <ChatBenchHeader chatId="c1" />
    </PhoneHeaderHostContext>
  )
}

afterEach(() => {
  vi.restoreAllMocks()
  useHistoryPanel.setState({ open: false })
})

describe("ChatBenchHeader on a phone", () => {
  it("opens the chat history from the header", async () => {
    screenWidth(400)
    fakeApi({
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, { turns: [] }),
    })
    const { user } = await renderSignedIn(<PhoneHost />)
    const history = await screen.findByRole("button", { name: "History" })
    expect(history).toHaveAttribute("aria-expanded", "false")
    await user.click(history)
    expect(useHistoryPanel.getState().open).toBe(true)
  })
})
