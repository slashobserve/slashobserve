import { screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { datasourceKeys, observeKeys } from "@/api/keys"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { useHistoryPanel } from "@/chat/history-store"
import { PanelHostContext } from "@/shell/side-panel"
import { ActionsHostContext } from "@/shell/top-row-actions"

import { HomePage } from "./home-page"

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "u1", role: "editor" } }),
}))
vi.mock("./activity-lists", () => ({
  NeedsYouList: () => <p>Needs you list</p>,
  PickUpList: () => null,
  WorkingNowList: () => null,
}))
vi.mock("@/chat/recent-chats", () => ({
  RecentChats: () => <p>Recent chats list</p>,
}))
vi.mock("@/home/dashboards-section", () => ({ DashboardsSection: () => null }))
vi.mock("@/prompts/saved-prompts", () => ({ SavedPrompts: () => null }))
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

function render(
  datasources: unknown[],
  creating = false,
  onCreatingChange: (creating: boolean) => void = () => undefined
) {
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
  const actions = document.createElement("div")
  const panels = document.createElement("div")
  document.body.append(actions, panels)
  return renderWithProviders(
    <ActionsHostContext value={actions}>
      <PanelHostContext value={panels}>
        <HomePage creating={creating} onCreatingChange={onCreatingChange} />
      </PanelHostContext>
    </ActionsHostContext>,
    { queryClient, route: { path: "/", url: "/" } }
  )
}

afterEach(() => {
  useHistoryPanel.setState({ open: false })
  document.body.replaceChildren()
})

describe("HomePage", () => {
  it("starts as the Ask page does, with Home's lists after the recent chats", async () => {
    render([{ uid: "prom", type: "prometheus", healthy: true }])
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "What do you want to see?",
      })
    ).toBeVisible()
    expect(
      screen.getByText(
        "Every answer here is for the scope above. Change it once, every run uses it."
      )
    ).toBeVisible()
    const box = await screen.findByRole("textbox", {
      name: "Message the agent",
    })
    expect(box).toBeEnabled()
    expect(box).toHaveAttribute("placeholder", "Ask about the last 1h")
    expect(screen.queryByRole("tablist", { name: "What to start" })).toBeNull()
    const recent = screen.getByText("Recent chats list")
    const needsYou = screen.getByText("Needs you list")
    expect(
      recent.compareDocumentPosition(needsYou) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(screen.getByRole("region", { name: "Start here" })).toBeVisible()
  })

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
  })

  it("lists the suggestions as rows", async () => {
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
  })

  it("opens a new observation from the header and closes History", async () => {
    useHistoryPanel.setState({ open: true })
    const onCreatingChange = vi.fn()
    const { user } = render(
      [{ uid: "prom", type: "prometheus", healthy: true }],
      false,
      onCreatingChange
    )
    await user.click(
      await screen.findByRole("button", { name: "New observation" })
    )
    expect(onCreatingChange).toHaveBeenCalledWith(true)
    expect(useHistoryPanel.getState().open).toBe(false)
  })

  it("shows the new observation panel with a note and the agent start", async () => {
    const onCreatingChange = vi.fn()
    const { user } = render(
      [{ uid: "prom", type: "prometheus", healthy: true }],
      true,
      onCreatingChange
    )
    const panel = await screen.findByRole("complementary", {
      name: "New observation",
    })
    expect(within(panel).getByLabelText("Title")).toBeVisible()
    expect(within(panel).getByLabelText(/First note/)).toBeVisible()
    await user.click(within(panel).getByRole("button", { name: "Cancel" }))
    expect(onCreatingChange).toHaveBeenCalledWith(false)
  })
})
