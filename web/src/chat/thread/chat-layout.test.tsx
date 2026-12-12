import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { routes, request } from "@/test/thread-fixtures"
import { renderApp } from "@/test/web-app"

describe("chat with a thread beside it", () => {
  it("keeps the chat mounted when the thread opens and closes", async () => {
    const { user, router } = renderApp("/chats/c1", {
      routes: routes(request()),
    })
    const card = await screen.findByRole("link", {
      name: /^Open thread:/,
    })
    const row = card.closest("article")
    expect(row).not.toBeNull()
    await user.click(card)
    expect(await screen.findByRole("heading", { name: "Thread" })).toBeVisible()
    expect(router.state.location.pathname).toBe("/chats/c1/t/m1")
    expect(row?.isConnected).toBe(true)
    await user.click(screen.getByRole("button", { name: "Close thread" }))
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/chats/c1")
    )
    expect(row?.isConnected).toBe(true)
  })

  it("leaves the chat for the page placement of the thread", async () => {
    renderApp("/chats/c1/t/m1?view=page", { routes: routes(request()) })
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "payment timed out after its 13:40 deploy",
      })
    ).toBeVisible()
    expect(screen.queryByRole("link", { name: /^Open thread:/ })).toBeNull()
  })
})
