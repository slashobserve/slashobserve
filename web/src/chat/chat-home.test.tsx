import { screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { dashboardKeys, datasourceKeys, observeKeys } from "@/api/keys"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { ChatHome } from "./chat-home"

const navigate = vi.hoisted(() => vi.fn())

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
  useRouteContext: () => ({ principal: { id: "u1", role: "editor" } }),
}))
vi.mock("@/home/dashboards-section", () => ({ DashboardsSection: () => null }))
vi.mock("@/prompts/saved-prompts", () => ({ SavedPrompts: () => null }))
vi.mock("./recent-chats", () => ({ RecentChats: () => null }))

const mine = "2f0f2c1e-6a53-4a35-8a0e-1d3b0d1f7a11"
const theirs = "9b1c5a42-1c9e-4d5e-9a67-3f8e2d1c0b44"
const readOnly = "4e7a2b19-8c3d-4f5e-a6b7-1c2d3e4f5a6b"

function dashboard(
  id: string,
  title: string,
  edit: boolean,
  updatedBy = "someone-else",
  comment = true
) {
  return {
    id,
    title,
    permissions: { comment, edit },
    updated_by: { kind: "user", id: updatedBy, name: "Someone" },
  }
}

function render(
  props: {
    initialPrompt?: string
    dashboardId?: string
    kind?: "investigate" | "revise"
  } = {},
  withTitles = true,
  titles = [
    dashboard(theirs, "Someone else's board", false),
    dashboard(mine, "Payments", true),
    dashboard(readOnly, "Board", false, "someone-else", false),
  ],
  datasources: unknown[] = [{ uid: "prom", type: "prometheus", healthy: true }]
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
  if (withTitles) {
    queryClient.setQueryData(dashboardKeys.titles(), {
      dashboards: titles,
    })
  }
  return renderWithProviders(<ChatHome {...props} />, {
    queryClient,
    route: { path: "/", url: "/" },
  })
}

const fetch = vi.fn<(request: Request) => Promise<Response>>(() =>
  Promise.resolve(
    new Response("[]", {
      status: 200,
      headers: { "Content-Type": "application/json" },
    })
  )
)

beforeEach(() => vi.stubGlobal("fetch", completing(fetch)))

afterEach(() => {
  navigate.mockReset()
  fetch.mockClear()
  vi.unstubAllGlobals()
})

describe("ChatHome", () => {
  it("offers a revision only of a dashboard the person can edit", async () => {
    render()
    expect(
      await screen.findByRole("button", {
        name: "Revise Add a latency row to Payments",
      })
    ).toBeInTheDocument()
    expect(screen.queryByText(/Someone else's board/)).not.toBeInTheDocument()
  })

  it("offers the dashboard the person edited last, not the newest one", async () => {
    render({}, true, [
      dashboard(theirs, "Updated a minute ago by a teammate", true),
      dashboard(mine, "Payments", true, "u1"),
    ])
    expect(
      await screen.findByRole("button", {
        name: "Revise Add a latency row to Payments",
      })
    ).toBeInTheDocument()
  })

  it("fills the box through the address instead of sending the revision", async () => {
    const { user } = render()
    await user.click(
      await screen.findByRole("button", {
        name: "Revise Add a latency row to Payments",
      })
    )
    expect(navigate).toHaveBeenCalledWith({
      to: "/ask",
      search: {
        prompt: "Add a latency row to Payments",
        dashboard: mine,
        kind: "revise",
      },
    })
    const posts = fetch.mock.calls.filter(
      ([request]) => request.method === "POST"
    )
    expect(posts).toEqual([])
  })

  it("shows the dashboard to ask about as a chip that can be removed", async () => {
    const { user } = render({
      initialPrompt: "Add a latency row to Payments",
      dashboardId: mine,
    })
    expect(
      await screen.findByRole("textbox", { name: "Message the agent" })
    ).toHaveValue("Add a latency row to Payments")
    const chips = screen.getByRole("list", { name: "Context" })
    expect(chips).toHaveTextContent("Dashboard: Payments")
    await user.click(
      screen.getByRole("button", { name: "Remove Dashboard: Payments" })
    )
    expect(navigate).toHaveBeenCalledWith({
      to: "/ask",
      search: { prompt: "Add a latency row to Payments" },
      replace: true,
    })
  })

  it("picks the kind the address names", async () => {
    render({
      initialPrompt: "Add a latency row to Payments",
      dashboardId: mine,
      kind: "revise",
    })
    await screen.findByRole("list", { name: "Context" })
    expect(screen.getByRole("button", { name: "Revise" })).toHaveAttribute(
      "aria-pressed",
      "true"
    )
    expect(screen.getByRole("button", { name: "Ask" })).toHaveAttribute(
      "aria-pressed",
      "false"
    )
  })

  it("says why there is no chip for a dashboard the person cannot comment on", async () => {
    render({ initialPrompt: "Add a row", dashboardId: readOnly })
    await screen.findByRole("textbox", { name: "Message the agent" })
    expect(
      screen.queryByRole("list", { name: "Context" })
    ).not.toBeInTheDocument()
    expect(
      screen.getByText(
        "You cannot ask about Board, because you cannot comment on it; this message asks without it."
      )
    ).toBeVisible()
  })

  it("shows a dashboard the person can comment on but not edit as a chip too", async () => {
    render({ initialPrompt: "Add a row", dashboardId: theirs })
    await screen.findByRole("textbox", { name: "Message the agent" })
    expect(screen.getByRole("list", { name: "Context" })).toHaveTextContent(
      "Someone else's board"
    )
  })

  it("asks about the dashboard in the chip without changing it", async () => {
    fetch.mockImplementation(() =>
      Promise.resolve(
        new Response(JSON.stringify({ request: { id: "r1", prompt: "q" } }), {
          status: 202,
          headers: { "Content-Type": "application/json" },
        })
      )
    )
    const { user } = render({
      initialPrompt: "Add a latency row to Payments",
      dashboardId: mine,
    })
    await user.type(
      await screen.findByRole("textbox", { name: "Message the agent" }),
      "{Enter}"
    )
    const post = await vi.waitFor(() => {
      const found = fetch.mock.calls.find(
        ([request]) => request.method === "POST"
      )
      expect(found).toBeDefined()
      return found![0]
    })
    expect(await post.clone().json()).toMatchObject({
      prompt: "Add a latency row to Payments",
      kind: "ask",
      dashboard_id: mine,
    })
  })

  it("looks up a dashboard to ask about that the title list does not hold", async () => {
    const far = "5c1d9a40-7a3b-4e2f-8c55-0d9e6b2a1f33"
    fetch.mockImplementation((request) => {
      const path = new URL(request.url).pathname
      const body = path.endsWith(`/dashboards/${far}`)
        ? {
            dashboard: dashboard(far, "Archive", true),
            version: { version: 1 },
          }
        : { dashboards: [dashboard(mine, "Payments", true)] }
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    })
    render({ initialPrompt: "Add a row", dashboardId: far })
    const chips = await screen.findByRole("list", { name: "Context" })
    expect(chips).toHaveTextContent("Archive")
  })

  it("offers questions and moves from the data and starts them as their kind", async () => {
    fetch.mockImplementation((request) => {
      const path = new URL(request.url).pathname
      const body =
        request.method === "POST"
          ? { request: { id: "r1", prompt: "q" } }
          : path.endsWith("/signals/suggestions")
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
              : []
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: request.method === "POST" ? 202 : 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    })
    const { user } = render()
    const suggested = await screen.findByRole("group", {
      name: "Suggested questions",
    })
    expect(
      within(suggested).getByRole("button", {
        name: "Investigate Why did payments errors rise at 20:41?",
      })
    ).toBeInTheDocument()
    expect(
      screen.queryByRole("group", { name: "Example prompts" })
    ).not.toBeInTheDocument()
    const changed = screen.getByRole("region", { name: "What changed" })
    expect(changed).toHaveTextContent(
      "The biggest moves in the last 1h, against the hour before."
    )
    expect(changed).toHaveTextContent(/payments errors per minute\s*up 6x/)
    await user.click(
      screen.getByRole("button", {
        name: "Investigate: Why is payments errors per minute up 6x?",
      })
    )
    const post = await vi.waitFor(() => {
      const found = fetch.mock.calls.find(
        ([request]) => request.method === "POST"
      )
      expect(found).toBeDefined()
      return found![0]
    })
    expect(await post.clone().json()).toMatchObject({
      prompt: "Why is payments errors per minute up 6x?",
      kind: "investigate",
      from: "now-1h",
      to: "now",
    })
  })

  it("says every answer uses the scope and words the box from it", async () => {
    render()
    expect(
      await screen.findByText(
        "Every answer here is for the scope above. Change it once, every run uses it."
      )
    ).toBeVisible()
    expect(
      screen.getByRole("textbox", { name: "Message the agent" })
    ).toHaveAttribute("placeholder", "Ask about the last 1h")
  })

  it("points to setup and sends nothing while no datasource is listed", async () => {
    render({}, true, undefined, [])
    const box = await screen.findByRole("textbox", {
      name: "Message the agent",
    })
    expect(box).toBeDisabled()
    expect(box).toHaveAttribute(
      "placeholder",
      "Add a datasource to ask. The agent will not answer from memory."
    )
    expect(screen.getByRole("button", { name: "Send" })).toHaveAttribute(
      "aria-disabled",
      "true"
    )
    expect(
      screen.getByRole("heading", { name: "Nothing to observe yet" })
    ).toBeVisible()
    expect(
      screen.queryByRole("group", { name: "Example prompts" })
    ).not.toBeInTheDocument()
    expect(
      fetch.mock.calls.filter(([request]) =>
        new URL(request.url).pathname.startsWith("/api/v1/signals/")
      )
    ).toEqual([])
  })

  it("keeps the box closed while the dashboard to ask about is being found", async () => {
    fetch.mockImplementation(() => new Promise<Response>(() => undefined))
    render({ initialPrompt: "Add a row", dashboardId: mine }, false)
    expect(
      await screen.findByRole("textbox", { name: "Message the agent" })
    ).toBeDisabled()
  })
})
