import { screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { datasourceKeys, observeKeys } from "@/api/keys"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { HomePage } from "./home-page"
import type { HomeTab } from "./home-tab"

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "u1", role: "editor" } }),
}))
vi.mock("./activity-lists", () => ({
  NeedsYouList: () => null,
  PickUpList: () => null,
  WorkingNowList: () => null,
}))
vi.mock("./tab-lists", () => ({
  OpenObservationsList: () => null,
  RecentImportsList: () => null,
}))
vi.mock("@/chat/recent-chats", () => ({ RecentChats: () => null }))
vi.mock("./home-dashboard-notice", () => ({
  HomeDashboardNotice: () => null,
}))

const fetch = vi.fn<(request: Request) => Promise<Response>>(() =>
  Promise.resolve(Response.json({ dashboards: [] }))
)

beforeEach(() => vi.stubGlobal("fetch", completing(fetch)))
afterEach(() => vi.unstubAllGlobals())

const signals = (request: Request) => {
  const path = new URL(request.url).pathname
  const body = path.endsWith("/signals/suggestions")
    ? {
        window_seconds: 3600,
        suggestions: [
          {
            kind: "investigate",
            text: "Why did payments errors rise at 20:41?",
            basis: "changed",
          },
        ],
      }
    : path.endsWith("/signals/changed")
      ? {
          window_seconds: 3600,
          refresh_seconds: 300,
          moves: [
            {
              service: "payments",
              measure: "errors_per_minute",
              label: "errors per minute",
              datasource: "prom",
              previous: 1,
              current: 6,
              factor: 6,
              direction: "up",
              change: "up 6x",
            },
          ],
          read: [],
          unavailable: [],
        }
      : { dashboards: [] }
  return Promise.resolve(Response.json(body))
}

function render(datasources: unknown[], tab: HomeTab = "ask") {
  const queryClient = testQueryClient()
  queryClient.setQueryData(observeKeys.agent(), {
    available: true,
    provider: "anthropic",
    model: "claude-haiku-5-5",
    effort: "medium",
    daily_max_cost_usd: null,
    today_cost_usd: null,
  })
  queryClient.setQueryData(datasourceKeys.list(), { datasources })
  return renderWithProviders(<HomePage tab={tab} onTabChange={() => {}} />, {
    queryClient,
    route: { path: "/", url: "/" },
  })
}

describe("HomePage", () => {
  it("points to setup and sends nothing while no datasource is listed", async () => {
    render([])
    const box = await screen.findByRole("textbox", {
      name: "Message the agent",
    })
    expect(box).toBeDisabled()
    expect(box).toHaveAttribute(
      "placeholder",
      "Add a datasource to ask. The agent will not answer from memory."
    )
    expect(
      screen.getByRole("heading", { name: "Nothing to observe yet" })
    ).toBeVisible()
    expect(screen.queryByRole("group", { name: "Example prompts" })).toBeNull()
  })

  it("asks as usual once a datasource is listed", async () => {
    render([{ uid: "prom", type: "prometheus", healthy: true }])
    const box = await screen.findByRole("textbox", {
      name: "Message the agent",
    })
    expect(box).toBeEnabled()
    expect(box).toHaveAttribute("placeholder", "Ask about the last 1h")
    expect(
      screen.queryByRole("heading", { name: "Nothing to observe yet" })
    ).toBeNull()
  })

  it("lists the suggestions as rows and the moves under them on the Ask tab", async () => {
    fetch.mockImplementation(signals)
    render([{ uid: "prom", type: "prometheus", healthy: true }])
    const suggested = await screen.findByRole("group", {
      name: "Suggested questions",
    })
    expect(
      within(suggested).getByRole("button", {
        name: "Investigate Why did payments errors rise at 20:41?",
      })
    ).toBeVisible()
    expect(
      await screen.findByRole("region", { name: "What changed" })
    ).toHaveTextContent(/payments errors per minute\s*up 6x/)
  })

  it("lists neither on another tab", async () => {
    fetch.mockImplementation(signals)
    render([{ uid: "prom", type: "prometheus", healthy: true }], "import")
    await vi.waitFor(() =>
      expect(
        fetch.mock.calls.some(([request]) =>
          request.url.includes("/signals/changed")
        )
      ).toBe(true)
    )
    expect(
      await screen.findByRole("tab", { name: "Import a dashboard" })
    ).toBeVisible()
    expect(
      screen.queryByRole("group", { name: "Suggested questions" })
    ).toBeNull()
    expect(screen.queryByRole("region", { name: "What changed" })).toBeNull()
  })
})
