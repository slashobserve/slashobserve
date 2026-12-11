import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { pageOf } from "@/test/paged"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"

import type { SavedAgent } from "./queries"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000f1"

const connection: NonNullable<SavedAgent["a2a"]> = {
  card_url: "https://incidents.acme.internal/.well-known/agent-card.json",
  binding: "JSONRPC",
  endpoint_url: "https://incidents.acme.internal/a2a",
  skills: [
    { id: "triage", name: "Triage an alert", description: "" },
    { id: "page", name: "Page on-call", description: "" },
  ],
  auth_kind: "bearer",
  secret_set: true,
  role: "viewer",
  write_mode: "propose",
  allow_private: false,
  card_fetched_at: "2026-12-10T10:00:00Z",
}

function a2aAgent(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgent, {
    id: agentId,
    name: "Incident bot",
    owner: { kind: "user", id: "u1", name: "Sam King" },
    instructions: "",
    datasource_uids: [],
    folder_ids: [],
    tools: [],
    tell: { users: [], teams: [] },
    model: null,
    effort: null,
    activation: "manual",
    cost_cap_usd: 0,
    monthly_cap_usd: 0,
    spent_this_month_usd: 0,
    state: "active",
    state_changed_at: "2026-12-10T10:00:00Z",
    observation_id: null,
    allowed_actions: ["update", "pause", "delete"],
    runs: null,
    protocol: "a2a",
    a2a: connection,
    ...patch,
  })
}

function listItem(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.AgentListItem, {
    id: agentId,
    kind: "a2a",
    name: "Incident bot",
    state: "unreachable",
    owner: { kind: "user", id: "u1", name: "Sam King" },
    last_run: null,
    month_cost_usd: null,
    month_unpriced_runs: 0,
    presence: null,
    last_seen_at: null,
    updated_at: "2026-12-10T10:00:00Z",
    monthly_cap_usd: 50,
    triggers: [],
    trigger_count: 0,
    role: "editor",
    endpoint_host: "agent.example",
    write_mode: "propose",
    connected_at: null,
    ...patch,
  })
}

function overview(agents: ReturnType<typeof listItem>[]) {
  return fixture(componentSchemas.AgentsOverview, {
    observe_agent: null,
    agents,
    next_cursor: null,
    total_count: agents.length,
  })
}

function app(url: string, routes: Routes = {}, role = asRole("admin")) {
  return renderApp(url, {
    principal: role,
    routes: {
      "GET /agents": overview([listItem()]),
      "GET /agents/connected": pageOf("connected", []),
      ...routes,
    },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("A2A agents tab", () => {
  it("lists the A2A agents with their state and links each to its page", async () => {
    const { calls } = app("/agents?tab=a2a")
    const grid = await screen.findByRole("grid", { name: "A2A agents" })
    expect(
      within(grid).getByRole("link", { name: "Incident bot" })
    ).toHaveAttribute("href", `/agents/saved/${agentId}`)
    expect(within(grid).getByText("Sam King")).toBeInTheDocument()
    expect(within(grid).getByText("Unreachable")).toBeInTheDocument()
    expect(calls("GET", "/agents").at(-1)?.search.get("kind")).toBe("a2a")
  })

  it("adds an A2A agent from its card and shows the card it read", async () => {
    const { user, calls, queryClient } = app("/agents?tab=a2a", {
      "GET /agents": overview([]),
      "POST /saved-agents": a2aAgent(),
    })
    await user.click(
      await screen.findByRole("button", { name: "Add an A2A agent" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    expect(
      within(panel).getByRole("tab", { name: "A2A agent" })
    ).toHaveAttribute("aria-selected", "true")
    await user.click(within(panel).getByRole("button", { name: "Add agent" }))
    expect(
      await within(panel).findByText(
        "Enter the agent card URL or the agent's base URL."
      )
    ).toBeInTheDocument()
    await user.type(
      within(panel).getByLabelText("Agent card URL"),
      "https://incidents.acme.internal"
    )
    await user.click(within(panel).getByLabelText("Sign-in"))
    await user.click(
      await screen.findByRole("option", { name: "Bearer token" })
    )
    await user.type(within(panel).getByLabelText("Token"), "s3cret")
    await user.click(
      within(panel).getByRole("radio", { name: "Written directly" })
    )
    await user.click(within(panel).getByRole("button", { name: "Add agent" }))
    const card = await within(panel).findByRole("region", {
      name: "Incident bot agent card",
    })
    expect(within(card).getByText("A2A 1.0 · JSON-RPC")).toBeInTheDocument()
    expect(within(card).getByText("Triage an alert")).toBeInTheDocument()
    expect(calls("POST", "/saved-agents")[0]?.body).toEqual({
      protocol: "a2a",
      card_url: "https://incidents.acme.internal",
      auth_kind: "bearer",
      secret: "s3cret",
      role: "viewer",
      write_mode: "direct",
      allow_private: false,
    })
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    await waitFor(() => {
      expect(
        screen.queryByRole("complementary", { name: "Connect an agent" })
      ).toBeNull()
    })
    await waitFor(() => {
      expect(queryClient.getMutationCache().getAll()).toHaveLength(0)
    })
  })

  it("says why the server could not use the card", async () => {
    const { user } = app("/agents?tab=a2a&connect=1", {
      "POST /saved-agents": problem(422, "a2a_card_unreachable"),
    })
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    await user.type(
      within(panel).getByLabelText("Agent card URL"),
      "https://down.example"
    )
    await user.click(within(panel).getByRole("button", { name: "Add agent" }))
    expect(
      await within(panel).findByText(/could not read the agent card/)
    ).toBeInTheDocument()
  })

  it("tells an Editor that only an Admin adds one", async () => {
    app("/agents?tab=a2a&connect=1", {}, asRole("editor"))
    const panel = await screen.findByRole("complementary", {
      name: "Connect an agent",
    })
    expect(
      within(panel).getByText("Only an Admin adds an A2A agent.")
    ).toBeInTheDocument()
    expect(
      within(panel).queryByRole("button", { name: "Add agent" })
    ).toBeNull()
  })
})

describe("A2A agent in the saved agents list and on its page", () => {
  it("names the endpoint and what happens to its changes in the list", async () => {
    app("/agents", {
      "GET /saved-agents": pageOf("saved_agents", [a2aAgent()]),
    })
    const grid = await screen.findByRole("grid", { name: "Saved agents" })
    expect(
      within(grid).getByText("A2A · incidents.acme.internal · proposes")
    ).toBeInTheDocument()
    expect(within(grid).getAllByText("Its own")).toHaveLength(2)
  })

  it("shows the connection and rotates the secret alone", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: a2aAgent(),
      [`PATCH /saved-agents/${agentId}`]: a2aAgent(),
    })
    expect(
      await screen.findByRole("heading", { name: "Incident bot" })
    ).toBeInTheDocument()
    expect(
      screen.getByText("Bearer token, with a stored secret")
    ).toBeInTheDocument()
    expect(
      screen.getByText("Proposed for a person to apply")
    ).toBeInTheDocument()
    expect(screen.queryByText("Instructions")).toBeNull()
    await user.click(screen.getByRole("button", { name: "Edit" }))
    const panel = await screen.findByRole("complementary", {
      name: "Edit Incident bot",
    })
    await user.type(within(panel).getByLabelText("Token"), "rotated")
    await user.click(
      within(panel).getByRole("checkbox", { name: "Read the agent card again" })
    )
    await user.click(within(panel).getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("PATCH", `/saved-agents/${agentId}`)[0]?.body).toEqual({
        secret: "rotated",
        refresh_card: true,
      })
    })
  })

  it("shows the server's reason when a change needs the secret again", async () => {
    const { user } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: a2aAgent(),
      [`PATCH /saved-agents/${agentId}`]: problem(422, "a2a_secret_needed"),
    })
    await user.click(await screen.findByRole("button", { name: "Edit" }))
    const panel = await screen.findByRole("complementary", {
      name: "Edit Incident bot",
    })
    const url = within(panel).getByLabelText("Agent card URL")
    await user.clear(url)
    await user.type(url, "https://moved.example")
    await user.click(within(panel).getByRole("button", { name: "Save agent" }))
    expect(
      await within(panel).findByText(/Enter the secret again/)
    ).toBeInTheDocument()
  })
})
