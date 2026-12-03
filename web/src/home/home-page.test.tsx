import { screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { datasourceKeys, observeKeys } from "@/api/keys"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { HomePage } from "./home-page"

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
  RecentChatsList: () => null,
  RecentImportsList: () => null,
}))
vi.mock("./home-dashboard-notice", () => ({
  HomeDashboardNotice: () => null,
}))

const fetch = vi.fn<(request: Request) => Promise<Response>>(() =>
  Promise.resolve(Response.json({ dashboards: [] }))
)

beforeEach(() => vi.stubGlobal("fetch", completing(fetch)))
afterEach(() => vi.unstubAllGlobals())

function render(datasources: unknown[]) {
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
  return renderWithProviders(<HomePage tab="ask" onTabChange={() => {}} />, {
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
    expect(
      await screen.findByRole("textbox", { name: "Message the agent" })
    ).toBeEnabled()
    expect(
      screen.queryByRole("heading", { name: "Nothing to observe yet" })
    ).toBeNull()
  })
})
