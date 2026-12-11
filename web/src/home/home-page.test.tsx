import { screen, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { asRole, renderApp } from "@/test/web-app"

afterEach(() => {
  vi.unstubAllGlobals()
})

function home(builtinAgent: boolean) {
  return renderApp("/", {
    principal: asRole("editor"),
    routes: {
      "GET /me": fixture(componentSchemas.Me, {
        ...asRole("editor"),
        builtin_agent: builtinAgent,
        studio: builtinAgent,
      }),
    },
  })
}

describe("Home with the built-in agent", () => {
  it("offers a new observation and no All chats while it is on", async () => {
    home(true)
    expect(
      await screen.findByRole("button", { name: "New observation" })
    ).toBeInTheDocument()
    const scope = screen.getByRole("region", { name: "Scope of this chat" })
    expect(within(scope).queryByRole("link", { name: "All chats" })).toBeNull()
  })

  it("offers no new observation and ends the scope row with All chats while it is off", async () => {
    home(false)
    const scope = await screen.findByRole("region", {
      name: "Scope of this chat",
    })
    expect(
      await within(scope).findByRole("link", { name: "All chats" })
    ).toHaveAttribute("href", "/chats")
    expect(screen.queryByRole("button", { name: "New observation" })).toBeNull()
  })
})
