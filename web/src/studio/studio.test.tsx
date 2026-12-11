import { screen, waitFor, within } from "@testing-library/react"
import type userEvent from "@testing-library/user-event"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000c1"
const runId = "0a1b2c3d-0000-4000-8000-0000000000d1"
const observationId = "0a1b2c3d-0000-4000-8000-0000000000e1"

function savedAgent(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgent, {
    id: agentId,
    name: "Checkout watcher",
    owner: { kind: "user", id: "u1", name: "Ada Lovelace" },
    instructions: "Watch checkout for errors.",
    datasource_uids: [],
    folder_ids: [],
    tools: ["query_range"],
    tell: { users: [], teams: [] },
    model: null,
    effort: null,
    activation: "manual",
    cost_cap_usd: 1.5,
    monthly_cap_usd: 40,
    spent_this_month_usd: 12.4,
    state: "active",
    state_changed_at: "2026-12-04T10:00:00Z",
    observation_id: observationId,
    allowed_actions: ["update", "pause", "run", "delete"],
    runs: null,
    ...patch,
  })
}

const tools = {
  tools: [
    { name: "query_range", description: "Read a metric over time" },
    { name: "search_logs", description: "Search logs" },
  ],
}

function app(url: string, routes: Routes = {}, role = asRole("editor")) {
  return renderApp(url, {
    principal: role,
    routes: { "GET /saved-agent-tools": tools, ...routes },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Saved agents tab", () => {
  it("is the first tab and lists agents with a Run now button", async () => {
    const { user, calls } = app("/agents", {
      "GET /saved-agents": {
        saved_agents: [
          savedAgent(),
          savedAgent({
            id: "0a1b2c3d-0000-4000-8000-0000000000c2",
            name: "Cart",
            state: "stopped_lost_access",
            allowed_actions: ["update", "resume", "delete"],
          }),
        ],
        next_cursor: null,
        total_count: 2,
      },
      [`POST /saved-agents/${agentId}/run`]: {
        run_id: runId,
        state: "queued",
      },
    })
    const tabs = await screen.findAllByRole("tab")
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      "Saved agents",
      "Observer",
      "Connected agents",
      "A2A agents",
      "Service accounts",
    ])
    const grid = await screen.findByRole("grid", { name: "Saved agents" })
    expect(
      within(grid).getByRole("link", { name: "Checkout watcher" })
    ).toHaveAttribute("href", `/agents/saved/${agentId}`)
    expect(within(grid).getAllByText("Acts as Ada Lovelace")).toHaveLength(2)
    expect(within(grid).getByText("Active")).toBeInTheDocument()
    expect(
      within(grid).getByText("Stopped: owner lost access")
    ).toBeInTheDocument()
    expect(
      within(grid).getAllByRole("button", { name: /Run .* now/ })
    ).toHaveLength(1)
    await user.click(
      within(grid).getByRole("button", { name: "Run Checkout watcher now" })
    )
    await waitFor(() => {
      expect(calls("POST", `/saved-agents/${agentId}/run`)).toHaveLength(1)
    })
  })

  it("shows the month's spend, the budget states and an Admin's Pause all", async () => {
    const { user, calls } = app(
      "/agents",
      {
        "GET /saved-agents": {
          saved_agents: [
            savedAgent(),
            savedAgent({
              id: "0a1b2c3d-0000-4000-8000-0000000000c2",
              name: "Ad canary",
              state: "paused_budget",
              spent_this_month_usd: 20,
              monthly_cap_usd: 20,
              allowed_actions: ["update", "delete"],
            }),
          ],
          next_cursor: null,
          total_count: 2,
        },
        "POST /saved-agents/pause-all": { changed: 2 },
      },
      asRole("admin")
    )
    const grid = await screen.findByRole("grid", { name: "Saved agents" })
    expect(within(grid).getByText("$12.40 of $40.00")).toBeInTheDocument()
    expect(within(grid).getByText("$20.00 of $20.00")).toBeInTheDocument()
    expect(within(grid).getByText("Paused: budget spent")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Pause all" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents/pause-all")).toHaveLength(1)
    })
  })

  it("pages the agents through the address and the pager", async () => {
    const everyone = Array.from({ length: 120 }, (_, index) =>
      savedAgent({
        id: `0a1b2c3d-0000-4000-8000-${String(index + 1000).padStart(12, "0")}`,
        name: `Agent ${String(index).padStart(3, "0")}`,
      })
    )
    const { user, router } = app("/agents", {
      "GET /saved-agents": (request: { search: URLSearchParams }) => {
        const limit = Number(request.search.get("limit"))
        const offset = Number(request.search.get("offset"))
        return {
          saved_agents: everyone.slice(offset, offset + limit),
          next_cursor: null,
          total_count: everyone.length,
        }
      },
    })
    const grid = await screen.findByRole("grid", { name: "Saved agents" })
    await within(grid).findByRole("link", { name: "Agent 000" })
    expect(screen.getByText(/1-50 of 120 saved agents/)).toBeInTheDocument()
    await user.click(screen.getByRole("link", { name: "Page 2" }))
    await within(grid).findByRole("link", { name: "Agent 050" })
    expect(router.state.location.search).toMatchObject({ page: "2" })
    expect(screen.getByText(/51-100 of 120 saved agents/)).toBeInTheDocument()
  })

  it("tells everyone when an Admin paused the agents and lets only an Admin resume them", async () => {
    const held = {
      saved_agents: [
        savedAgent({
          state: "paused_admin",
          allowed_actions: ["update", "delete"],
        }),
      ],
      next_cursor: null,
      total_count: 1,
    }
    const admin = app(
      "/agents",
      {
        "GET /saved-agents": held,
        "POST /saved-agents/resume-all": { changed: 1 },
      },
      asRole("admin")
    )
    expect(
      await screen.findByText(/1 saved agent is paused by an Admin since/)
    ).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Pause all" })).toBeNull()
    await admin.user.click(screen.getByRole("button", { name: "Resume all" }))
    await waitFor(() => {
      expect(admin.calls("POST", "/saved-agents/resume-all")).toHaveLength(1)
    })
  })

  it("offers an Editor neither Pause all nor Resume all", async () => {
    app("/agents", {
      "GET /saved-agents": {
        saved_agents: [
          savedAgent({
            state: "paused_admin",
            allowed_actions: ["update", "delete"],
          }),
        ],
        next_cursor: null,
        total_count: 1,
      },
    })
    await screen.findByText(/paused by an Admin since/)
    expect(screen.queryByRole("button", { name: "Pause all" })).toBeNull()
    expect(screen.queryByRole("button", { name: "Resume all" })).toBeNull()
  })

  it("invites an Editor to save the first agent", async () => {
    app("/agents", {
      "GET /saved-agents": {
        saved_agents: [],
        next_cursor: null,
        total_count: 0,
      },
    })
    expect(await screen.findByText("No saved agents yet")).toBeInTheDocument()
    expect(
      screen.getAllByRole("link", { name: "New agent" })[0]
    ).toHaveAttribute("href", "/agents/new")
  })

  it("offers a Viewer no New agent link", async () => {
    app(
      "/agents",
      {
        "GET /saved-agents": {
          saved_agents: [],
          next_cursor: null,
          total_count: 0,
        },
      },
      asRole("viewer")
    )
    await screen.findByText("No saved agents yet")
    expect(
      screen.queryByRole("link", { name: "New agent" })
    ).not.toBeInTheDocument()
  })

  it("offers a retry when the agents cannot be loaded", async () => {
    app("/agents", { "GET /saved-agents": problem(500, "internal", "Down") })
    expect(
      await screen.findByText("Could not load the saved agents")
    ).toBeInTheDocument()
  })
})

describe("Saved agent page", () => {
  it("shows the agent, its last runs and its actions", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({
        runs: [
          {
            id: runId,
            state: "failed",
            created_at: "2026-12-04T10:00:00Z",
            finished_at: "2026-12-04T10:01:00Z",
            failure_code: "saved_agent_refused",
          },
        ],
      }),
      [`POST /saved-agents/${agentId}/pause`]: savedAgent({ state: "paused" }),
    })
    expect(
      await screen.findByRole("heading", { name: "Checkout watcher" })
    ).toBeInTheDocument()
    expect(screen.getByText("Watch checkout for errors.")).toBeInTheDocument()
    expect(
      screen.getByText(/^Acts as Ada Lovelace\. Created/)
    ).toBeInTheDocument()
    expect(screen.getByText("At most $1.50 a run.")).toBeInTheDocument()
    expect(
      screen.getByText("$12.40 of $40.00 spent this month.")
    ).toBeInTheDocument()
    expect(screen.getByText("query_range")).toBeInTheDocument()
    expect(
      screen.getByText("Refused: the agent was paused or stopped")
    ).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "Open run" })).toHaveAttribute(
      "href",
      `/c/${runId}`
    )
    expect(
      screen.getByRole("link", { name: "Checkout watcher" })
    ).toHaveAttribute("href", `/o/${observationId}`)
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull()
    await user.click(screen.getByRole("button", { name: "Pause" }))
    await waitFor(() => {
      expect(calls("POST", `/saved-agents/${agentId}/pause`)).toHaveLength(1)
    })
  })

  it("offers Resume on a stopped agent and no Run now", async () => {
    app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({
        state: "stopped_lost_access",
        allowed_actions: ["update", "resume", "delete"],
      }),
    })
    await screen.findByRole("heading", { name: "Checkout watcher" })
    expect(screen.getByRole("button", { name: "Resume" })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /Run .* now/ })).toBeNull()
    expect(
      screen.getAllByText("Stopped: owner lost access").length
    ).toBeGreaterThan(0)
  })

  it("deletes the agent after a confirmation", async () => {
    const { user, calls, router } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
      [`DELETE /saved-agents/${agentId}`]: null,
      "GET /saved-agents": {
        saved_agents: [],
        next_cursor: null,
        total_count: 0,
      },
    })
    await user.click(await screen.findByRole("button", { name: "Delete" }))
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete agent" })
    )
    await waitFor(() => {
      expect(calls("DELETE", `/saved-agents/${agentId}`)).toHaveLength(1)
      expect(router.state.location.pathname).toBe("/agents")
    })
  })

  it("says when the agent is not found", async () => {
    app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: problem(404, "not_found", "Not found"),
    })
    expect(
      await screen.findByRole("heading", { name: "Saved agent not found" })
    ).toBeInTheDocument()
  })
})

async function openManual(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("button", { name: "Manual" }))
}

describe("Saved agent form", () => {
  it("saves a new agent with its scope, tools and budget", async () => {
    const { user, calls, router } = app("/agents/new", {
      "GET /datasources": pageOf("datasources", [
        fixture(componentSchemas.DatasourceStatus, {
          uid: "prom",
          name: "Prometheus",
          type: "prometheus",
        }),
      ]),
      "POST /saved-agents": savedAgent(),
      [`GET /saved-agents/${agentId}`]: savedAgent(),
    })
    await openManual(user)
    await user.type(await screen.findByLabelText("Name"), "Checkout watcher")
    await user.type(
      screen.getByLabelText("What to watch and when to report"),
      "Watch checkout for errors."
    )
    await user.click(
      await within(
        await screen.findByRole("list", { name: "Datasources" })
      ).findByRole("checkbox", { name: /Prometheus/ })
    )
    await user.click(
      await within(
        await screen.findByRole("list", { name: "Tools" })
      ).findByRole("checkbox", { name: /query_range/ })
    )
    const budget = screen.getByLabelText("Budget per run (USD)")
    await user.clear(budget)
    await user.type(budget, "2.5")
    const monthly = screen.getByLabelText("Budget per month (USD)")
    await user.clear(monthly)
    await user.type(monthly, "30")
    await user.click(screen.getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).toMatchObject({
      name: "Checkout watcher",
      instructions: "Watch checkout for errors.",
      datasource_uids: ["prom"],
      tools: ["query_range"],
      cost_cap_usd: 2.5,
      monthly_cap_usd: 30,
    })
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/agents/saved/${agentId}`)
    })
  })

  it("names the page once in the top row in either mode", async () => {
    const { user } = app("/agents/new")
    const breadcrumb = await screen.findByRole("navigation", {
      name: "Breadcrumb",
    })
    const titles = () =>
      breadcrumb.querySelectorAll("[data-slot=top-row-title] [aria-current]")
    await waitFor(() => expect(titles()).toHaveLength(1))
    await openManual(user)
    expect(titles()).toHaveLength(1)
  })

  it("refuses a run budget above the month's", async () => {
    const { user, calls } = app("/agents/new")
    await openManual(user)
    await user.type(await screen.findByLabelText("Name"), "Checkout watcher")
    await user.type(
      screen.getByLabelText("What to watch and when to report"),
      "Watch checkout."
    )
    const monthly = screen.getByLabelText("Budget per month (USD)")
    await user.clear(monthly)
    await user.type(monthly, "0.5")
    await user.click(screen.getByRole("button", { name: "Save agent" }))
    expect(
      await screen.findByText(
        "The budget per run cannot be more than the budget per month."
      )
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
  })

  it("asks for a name and instructions before saving", async () => {
    const { user, calls } = app("/agents/new")
    await openManual(user)
    await user.click(await screen.findByRole("button", { name: "Save agent" }))
    const message = await screen.findByText("Give the agent a name.")
    const name = screen.getByLabelText("Name")
    expect(name).toHaveAttribute("aria-invalid", "true")
    expect(name).toHaveAttribute("aria-describedby", message.id)
    await waitFor(() => {
      expect(name).toHaveFocus()
    })
    await user.type(name, "W")
    expect(screen.queryByText("Give the agent a name.")).toBeNull()
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
  })

  it("shows the server's reason when a save is refused", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents": problem(
        409,
        "saved_agent_name_taken",
        "Name taken"
      ),
    })
    await openManual(user)
    await user.type(await screen.findByLabelText("Name"), "Dup")
    await user.type(
      screen.getByLabelText("What to watch and when to report"),
      "x"
    )
    await user.click(screen.getByRole("button", { name: "Save agent" }))
    expect(
      await screen.findByText("Another saved agent already has this name.")
    ).toBeInTheDocument()
  })

  it("edits an agent by sending every field", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}/edit`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
      [`PATCH /saved-agents/${agentId}`]: savedAgent({ name: "Renamed" }),
    })
    const name = await screen.findByLabelText("Name")
    await user.clear(name)
    await user.type(name, "Renamed")
    await user.click(screen.getByRole("button", { name: "Save changes" }))
    await waitFor(() => {
      expect(calls("PATCH", `/saved-agents/${agentId}`)).toHaveLength(1)
    })
    expect(
      must(calls("PATCH", `/saved-agents/${agentId}`)[0]).body
    ).toMatchObject({
      name: "Renamed",
      instructions: "Watch checkout for errors.",
      tools: ["query_range"],
      model: "",
      effort: "",
      cost_cap_usd: 1.5,
    })
  })

  it("asks for the owner's tools when it edits an agent", async () => {
    const { calls } = app(`/agents/saved/${agentId}/edit`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
    })
    await screen.findByLabelText("Name")
    await waitFor(() => {
      expect(
        calls("GET", "/saved-agent-tools").map((call) =>
          call.search.get("agent_id")
        )
      ).toEqual([agentId])
    })
  })

  it("keeps an unavailable person on the tell list when it saves", async () => {
    const gone = "0a1b2c3d-0000-4000-8000-0000000000f1"
    const { user, calls } = app(`/agents/saved/${agentId}/edit`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({
        tell: { users: [{ id: gone, name: "" }], teams: [] },
      }),
      [`PATCH /saved-agents/${agentId}`]: savedAgent(),
    })
    const people = await screen.findByRole("list", { name: "People" })
    expect(within(people).getByText("Unavailable")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Save changes" }))
    await waitFor(() => {
      expect(calls("PATCH", `/saved-agents/${agentId}`)).toHaveLength(1)
    })
    expect(
      must(calls("PATCH", `/saved-agents/${agentId}`)[0]).body
    ).toMatchObject({ tell_user_ids: [gone] })
  })
})
