import { act, screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { agentKeys } from "@/api/keys"
import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { pageOf } from "@/test/paged"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"

const grantId = "0a1b2c3d-0000-4000-8000-0000000000a1"
const accountId = "0a1b2c3d-0000-4000-8000-0000000000b1"

const stats = {
  runs: 4,
  failed: 1,
  cost_usd: 0.5,
  unpriced_runs: 0,
  median_queue_wait_seconds: 30,
}

const overview = fixture(componentSchemas.AgentsOverview, {
  observe_agent: {
    enabled: true,
    provider: "anthropic",
    model: "claude-opus",
    scope: "workspace",
    last_7_days: stats,
  },
})

const connectedList = fixture(componentSchemas.AgentConnectedList, {
  connected: [
    {
      grant_id: grantId,
      client_name: "Claude Code",
      mode: "direct",
      presence: "listening",
      writes_7d: 7,
      last_7_days: stats,
    },
  ],
  total_count: 1,
})

const accountsList = fixture(componentSchemas.AgentServiceAccountList, {
  service_accounts: [
    {
      id: accountId,
      name: "ci-bot",
      presence: "offline",
      last_seen_at: null,
      last_7_days: stats,
    },
  ],
  total_count: 1,
})

function run(id: string, title: string, openable = true) {
  return fixture(componentSchemas.AgentRun, {
    id,
    title,
    state: "succeeded",
    openable,
    cost_usd: 0.25,
    requested_by: { kind: "user", name: "Grace Hopper" },
    dashboard: { id: "d1", title: "Checkout" },
    observation: { id: "o1", title: "Slow carts" },
  })
}

function agentsApp(
  url = "/agents",
  routes: Routes = {},
  role = asRole("admin")
) {
  return renderApp(url, {
    principal: role,
    routes: {
      "GET /agents": overview,
      "GET /agents/connected": connectedList,
      "GET /agents/service-accounts": accountsList,
      "GET /instance": fixture(componentSchemas.Instance, {
        mcp_url: "https://observe.example.com/mcp",
      }),
      ...routes,
    },
  })
}

function accountsHeader() {
  return must(
    screen.getByRole("heading", { name: "Service accounts that take runs" })
      .parentElement ?? undefined
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Agents page", () => {
  it("shows Observer, connected agents and service accounts on their tabs", async () => {
    const { user } = agentsApp("/agents?tab=observe")
    expect(
      await screen.findByRole("link", { name: "Observer" })
    ).toHaveAttribute("href", "/agents/observe")
    expect(screen.getByText("On")).toBeInTheDocument()
    expect(screen.getByText("anthropic claude-opus")).toBeInTheDocument()
    expect(screen.getAllByText("$0.50").length).toBeGreaterThan(0)
    await user.click(screen.getByRole("tab", { name: "Connected agents" }))
    const connected = await screen.findByRole("grid", {
      name: "Connected agents",
    })
    expect(
      within(connected).getByRole("link", { name: "Claude Code" })
    ).toHaveAttribute("href", `/agents/grant-${grantId}`)
    expect(within(connected).getByText("Listening")).toBeInTheDocument()
    expect(
      within(connected).getByRole("link", {
        name: "Manage Claude Code in Preferences",
      })
    ).toHaveAttribute("href", "/preferences#connected-agents")
    await user.click(screen.getByRole("tab", { name: "Service accounts" }))
    const accounts = await screen.findByRole("grid", {
      name: "Service accounts that take runs",
    })
    expect(
      within(accounts).getByRole("link", { name: "ci-bot" })
    ).toHaveAttribute("href", `/agents/sa-${accountId}`)
    expect(within(accounts).getByText("Never seen")).toBeInTheDocument()
    expect(
      within(accountsHeader()).getByRole("link", { name: "API keys" })
    ).toBeInTheDocument()
    expect(document.title).toBe("Agent Studio - SlashObserve")
  })

  it("says when no model is set and no agent is connected", async () => {
    const { user } = agentsApp(
      "/agents?tab=observe",
      {
        "GET /agents": {
          ...overview,
          observe_agent: {
            ...overview.observe_agent,
            enabled: false,
            model: null,
          },
        },
        "GET /agents/connected": pageOf("connected", []),
        "GET /agents/service-accounts": pageOf("service_accounts", []),
      },
      asRole("viewer")
    )
    expect(await screen.findByText("No model configured")).toBeInTheDocument()
    expect(screen.getByText("Off")).toBeInTheDocument()
    await user.click(screen.getByRole("tab", { name: "Connected agents" }))
    expect(
      await screen.findByText("No connected agents yet.")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("tab", { name: "Service accounts" }))
    expect(
      await screen.findByText("No service accounts take runs.")
    ).toBeInTheDocument()
    expect(
      within(accountsHeader()).queryByRole("link", { name: "API keys" })
    ).not.toBeInTheDocument()
  })

  it("changes a connected agent's mode", async () => {
    const { user, calls } = agentsApp("/agents?tab=connected", {
      [`PATCH /me/grants/${grantId}`]: fixture(
        componentSchemas.ConnectedAgent,
        {
          id: grantId,
          mode: "propose",
        }
      ),
    })
    await user.click(
      await screen.findByRole("combobox", { name: "Mode for Claude Code" })
    )
    await user.click(await screen.findByRole("option", { name: /Propose/ }))
    await waitFor(() => {
      expect(calls("PATCH", `/me/grants/${grantId}`)[0]?.body).toEqual({
        mode: "propose",
      })
    })
    await waitFor(() => {
      expect(calls("GET", "/agents/connected").length).toBeGreaterThan(1)
    })
  })

  it("pages the connected agents and the service accounts by offset", async () => {
    const { user, calls } = agentsApp("/agents?tab=connected", {
      "GET /agents/connected": (request: { search: URLSearchParams }) => ({
        ...connectedList,
        total_count: 120,
        connected: [
          {
            ...must(connectedList.connected[0]),
            client_name:
              request.search.get("offset") === "0"
                ? "First agent"
                : "Next agent",
          },
        ],
      }),
      "GET /agents/service-accounts": (request: {
        search: URLSearchParams
      }) => ({
        ...accountsList,
        total_count: 120,
        service_accounts: [
          {
            ...must(accountsList.service_accounts[0]),
            name:
              request.search.get("offset") === "0" ? "first-bot" : "next-bot",
          },
        ],
      }),
    })
    expect(await screen.findByText("First agent")).toBeInTheDocument()
    expect(screen.getByText("1-50 of 120 connected agents")).toBeInTheDocument()
    expect(calls("GET", "/agents/connected")[0]?.search.get("limit")).toBe("50")
    await user.click(screen.getByRole("button", { name: "Next page" }))
    expect(await screen.findByText("Next agent")).toBeInTheDocument()
    expect(
      screen.getByText("51-100 of 120 connected agents")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("tab", { name: "Service accounts" }))
    expect(await screen.findByText("first-bot")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Next page" }))
    expect(await screen.findByText("next-bot")).toBeInTheDocument()
    expect(
      screen.getByText("51-100 of 120 service accounts")
    ).toBeInTheDocument()
  })

  it("tells a service account the page is for people", async () => {
    agentsApp("/agents?tab=observe", {
      "GET /agents": problem(403, "user_session_required", "People only"),
    })
    expect(
      await screen.findByText("The Agents page is for signed-in people.")
    ).toBeInTheDocument()
  })

  it("offers a retry when the agents cannot be loaded", async () => {
    agentsApp("/agents?tab=observe", {
      "GET /agents": problem(500, "internal", "Down"),
    })
    expect(
      await screen.findByText("Could not load the agents")
    ).toBeInTheDocument()
  })

  it("opens the connect panel with the client command and closes it", async () => {
    const { user, router } = agentsApp("/agents?tab=connected")
    await user.click(
      await screen.findByRole("button", { name: "Connect an agent" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    expect(router.state.location.search).toEqual({
      tab: "connected",
      connect: "1",
    })
    expect(
      await within(panel).findByText(
        "claude mcp add --transport http slashobserve https://observe.example.com/mcp"
      )
    ).toBeInTheDocument()
    expect(
      within(panel).getByText("Waiting for Claude Code to connect")
    ).toBeInTheDocument()
    await user.click(within(panel).getByRole("button", { name: /Close/ }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ tab: "connected" })
    })
  })

  it("opens the connect panel from the empty connected list", async () => {
    const { user, router } = agentsApp("/agents?tab=connected", {
      "GET /agents/connected": pageOf("connected", []),
    })
    await screen.findByText("No connected agents yet.")
    const buttons = screen.getAllByRole("button", { name: "Connect an agent" })
    await user.click(must(buttons.at(-1)))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({
        tab: "connected",
        connect: "1",
      })
    })
  })

  it("says when the server address cannot be loaded", async () => {
    agentsApp("/agents?connect=1", {
      "GET /instance": problem(500, "internal", "Down"),
    })
    expect(
      await screen.findByText("Could not load the server address")
    ).toBeInTheDocument()
  })

  it("refreshes the connected agents table when the connect panel sees a new connection", async () => {
    let connected = connectedList.connected
    const { queryClient } = agentsApp("/agents?tab=connected&connect=1", {
      "GET /agents/connected": () => ({
        ...connectedList,
        connected,
        total_count: connected.length,
      }),
    })
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    await within(panel).findByText("Waiting for Claude Code to connect")
    const table = await screen.findByRole("grid", { name: "Connected agents" })
    expect(within(table).queryByText("Cursor")).not.toBeInTheDocument()
    connected = [
      ...connectedList.connected,
      {
        ...must(connectedList.connected[0]),
        grant_id: "g2",
        client_name: "Cursor",
      },
    ]
    await act(() =>
      queryClient.invalidateQueries({ queryKey: agentKeys.connectedEvery() })
    )
    expect(
      await within(panel).findByText("Connected: Cursor")
    ).toBeInTheDocument()
    expect(await within(table).findByText("Cursor")).toBeInTheDocument()
  })

  it("names a client as soon as it connects", async () => {
    let connected = connectedList.connected
    const { user, router, queryClient } = agentsApp("/agents?connect=1", {
      "GET /agents/connected": () => ({ ...connectedList, connected }),
    })
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    await within(panel).findByText("Waiting for Claude Code to connect")
    connected = [
      ...connectedList.connected,
      {
        ...must(connectedList.connected[0]),
        grant_id: "g2",
        client_name: "Cursor",
      },
    ]
    await act(() => queryClient.invalidateQueries({ queryKey: agentKeys.all }))
    expect(
      await within(panel).findByText("Connected: Cursor")
    ).toBeInTheDocument()
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ tab: "connected" })
    })
  })
})

describe("Agents page with the built-in agent off", () => {
  const off = {
    "GET /me": fixture(componentSchemas.Me, {
      ...asRole("admin"),
      builtin_agent: false,
      studio: false,
    }),
  }

  it("opens on Connected agents and offers no Saved agents or Observer tab", async () => {
    agentsApp("/agents", off)
    expect(
      await screen.findByRole("grid", { name: "Connected agents" })
    ).toBeInTheDocument()
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Connected agents",
      "Service accounts",
    ])
    expect(
      screen.queryByRole("link", { name: "New agent" })
    ).not.toBeInTheDocument()
  })

  it("shows Connected agents when the address asks for Observer", async () => {
    agentsApp("/agents?tab=observe", off)
    expect(
      await screen.findByRole("grid", { name: "Connected agents" })
    ).toBeInTheDocument()
  })

  it.each(["/agents/new", "/agents/saved/s1", "/agents/saved/s1/edit"])(
    "sends %s back to the Agents page",
    async (url) => {
      const { router } = agentsApp(url, off)
      await waitFor(() => {
        expect(router.state.location.pathname).toBe("/agents")
      })
      expect(
        await screen.findByRole("grid", { name: "Connected agents" })
      ).toBeInTheDocument()
    }
  )

  it("keeps the saved-agent pages when the built-in agent is on", async () => {
    const { router } = agentsApp("/agents/new")
    await screen.findByRole("heading", { name: "New agent" })
    expect(router.state.location.pathname).toBe("/agents/new")
  })
})

describe("Agent page", () => {
  it("shows Observer with its numbers and everyone's recent work", async () => {
    const { calls } = agentsApp("/agents/observe", {
      "GET /agents/runs": {
        scope: "workspace",
        items: [
          run("r1", "Why is checkout slow?"),
          run("r2", "Not mine", false),
        ],
        next_cursor: null,
      },
    })
    expect(
      await screen.findByRole("heading", { name: "Observer", level: 1 })
    ).toBeInTheDocument()
    expect(screen.getByText("Runs for anyone who asks")).toBeInTheDocument()
    expect(screen.getByText("Last 7 days, everyone")).toBeInTheDocument()
    expect(
      await screen.findByRole("link", { name: "Why is checkout slow?" })
    ).toHaveAttribute("href", "/c/r1")
    expect(screen.getByText("Not mine")).toBeInTheDocument()
    expect(
      screen.queryByRole("link", { name: "Not mine" })
    ).not.toBeInTheDocument()
    expect(screen.getAllByText("by Grace Hopper")).toHaveLength(2)
    expect(
      screen.getAllByRole("link", { name: "Checkout" })[0]
    ).toHaveAttribute("href", "/d/d1/checkout")
    expect(
      screen.getAllByRole("link", { name: "Slow carts" })[0]
    ).toHaveAttribute("href", "/o/o1")
    expect(calls("GET", "/agents/runs")[0]?.search.get("kind")).toBe("builtin")
    expect(calls("GET", "/agents/runs")[0]?.search.has("id")).toBe(false)
  })

  it("shows a connected agent with its mode, writes and runs", async () => {
    const { calls } = agentsApp(`/agents/grant-${grantId}`, {
      "GET /agents/runs": { scope: "you", items: [], next_cursor: null },
    })
    expect(
      await screen.findByRole("heading", { name: "Claude Code", level: 1 })
    ).toBeInTheDocument()
    expect(screen.getByText("Acts for Ada Lovelace")).toBeInTheDocument()
    expect(
      screen.getByRole("combobox", { name: "Mode for Claude Code" })
    ).toBeInTheDocument()
    expect(screen.getByText("Writes in 7 days")).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: "Manage in Preferences" })
    ).toBeInTheDocument()
    await waitFor(() => {
      expect(calls("GET", "/agents/runs")[0]?.search.get("id")).toBe(grantId)
    })
    expect(calls("GET", "/agents/runs")[0]?.search.get("kind")).toBe("grant")
  })

  it("shows a service account's runs and loads more", async () => {
    const { user, calls } = agentsApp(`/agents/sa-${accountId}`, {
      "GET /agents/runs": (request: { search: URLSearchParams }) =>
        request.search.get("cursor") === null
          ? { scope: "you", items: [run("r1", "First")], next_cursor: "c2" }
          : { scope: "you", items: [run("r2", "Second")], next_cursor: null },
    })
    expect(
      await screen.findByRole("heading", { name: "ci-bot", level: 1 })
    ).toBeInTheDocument()
    expect(screen.getByText("Service account")).toBeInTheDocument()
    expect(
      await screen.findByRole("link", { name: "First" })
    ).toBeInTheDocument()
    expect(screen.queryByText("by Grace Hopper")).not.toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Load more" }))
    expect(
      await screen.findByRole("link", { name: "Second" })
    ).toBeInTheDocument()
    expect(calls("GET", "/agents/runs")[1]?.search.get("cursor")).toBe("c2")
    expect(
      screen.queryByRole("button", { name: "Load more" })
    ).not.toBeInTheDocument()
  })

  it("offers a retry when recent work cannot be loaded", async () => {
    agentsApp("/agents/observe", {
      "GET /agents/runs": problem(500, "internal", "Down"),
    })
    expect(
      await screen.findByText("Could not load recent work")
    ).toBeInTheDocument()
  })

  it.each([
    ["an address that is no agent", "/agents/someone"],
    ["an agent that is not listed", "/agents/grant-unknown"],
  ])("says the agent is not found for %s", async (_, url) => {
    agentsApp(url)
    expect(
      await screen.findByRole("heading", { name: "Agent not found" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: "Back to Agent Studio" })
    ).toHaveAttribute("href", "/agents")
  })

  it.each([
    [
      problem(403, "user_session_required"),
      "The Agents page is for signed-in people.",
    ],
    [problem(500, "internal"), "Could not load this agent"],
  ])("says when the agent cannot be read", async (answer, text) => {
    agentsApp("/agents/observe", { "GET /agents": answer })
    expect(await screen.findByText(text)).toBeInTheDocument()
  })
})
