import { screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { RecentChats } from "./recent-chats"

afterEach(() => vi.unstubAllGlobals())

describe("RecentChats", () => {
  it("lists one row per chat with its kind, window and state", async () => {
    const urls: string[] = []
    vi.stubGlobal(
      "fetch",
      completing(
        vi.fn((input: Request | string, init?: RequestInit) => {
          const req =
            input instanceof Request ? input : new Request(input, init)
          urls.push(req.url)
          const body = {
            chats: [
              {
                id: "t1",
                title: "Checkout health dashboard",
                dashboard_id: "d1",
                dashboard_title: "Checkout health",
                observation_id: null,
                pinned_at: null,
                created_at: "2026-11-01T10:00:00Z",
                last_turn_at: "2026-11-02T10:00:00Z",
                turns: 3,
                last_turn: {
                  id: "t3",
                  state: "succeeded",
                  prompt: "x",
                  investigation: true,
                },
                owner: { kind: "user", name: "Ada" },
                read_only: false,
                scope: {
                  from: "now-6h",
                  to: "now",
                  time_zone: "UTC",
                  as_of: null,
                  datasource_uids: [],
                  services: [],
                },
              },
            ],
            next_cursor: null,
          }
          return Promise.resolve(
            new Response(JSON.stringify(body), {
              status: 200,
              headers: { "Content-Type": "application/json" },
            })
          )
        })
      )
    )
    renderWithProviders(<RecentChats />, { route: { path: "/", url: "/" } })
    expect(
      await screen.findByText("Checkout health dashboard")
    ).toBeInTheDocument()
    expect(
      screen.getByRole("heading", { name: "Your recent chats" })
    ).toBeVisible()
    expect(screen.getByRole("link", { name: "All chats" })).toHaveAttribute(
      "href",
      "/chats"
    )
    const row = screen.getByRole("link", { name: /Checkout health dashboard/ })
    expect(row).toHaveAttribute("href", "/c/t1")
    expect(row).toHaveTextContent("6h")
    expect(row).toHaveTextContent("Answered")
    expect(screen.getByRole("img", { name: "Investigation" })).toBeVisible()
    expect(urls.some((url) => url.includes("/api/v1/chats?limit=5"))).toBe(true)
  })

  it("takes the title the page gives it", async () => {
    vi.stubGlobal(
      "fetch",
      completing(
        vi.fn(() =>
          Promise.resolve(
            Response.json({
              chats: [
                {
                  id: "t1",
                  title: "Checkout health",
                  last_turn: null,
                  scope: null,
                },
              ],
              next_cursor: null,
            })
          )
        )
      )
    )
    renderWithProviders(<RecentChats title="Recent chats" />, {
      route: { path: "/", url: "/" },
    })
    expect(
      await screen.findByRole("heading", { name: "Recent chats" })
    ).toBeVisible()
    expect(await screen.findByText("Checkout health")).toBeInTheDocument()
  })
})
