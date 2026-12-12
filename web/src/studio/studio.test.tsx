import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { chatMessage, chatMessages } from "@/test/chat-messages"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"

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

function runThread(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgentRunThread, {
    kind: "thread",
    thread_id: "0a1b2c3d-0000-4000-8000-0000000000a1",
    firing_id: null,
    root_kind: "wake",
    at: "2026-12-04T10:00:00Z",
    text: "error_rate of checkout was 6.1, above 5",
    by: "Checkout watcher",
    trigger_id: "0a1b2c3d-0000-4000-8000-0000000000b1",
    trigger_kind: "rule",
    reason: null,
    reason_text: null,
    run: { id: runId, state: "succeeded" },
    finding: {
      title: "Checkout errors are up after the deploy",
      no_incident: false,
    },
    replies: 2,
    question: null,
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

const chatId = "0a1b2c3d-0000-4000-8000-0000000000c9"
const messagesPath = `/chats/${chatId}/messages`
const wakeId = "0a1b2c3d-0000-4000-8000-0000000000a1"
const runNowId = "0a1b2c3d-0000-4000-8000-0000000000a2"
const wakeRunId = "0a1b2c3d-0000-4000-8000-0000000000d1"
const runNowRunId = "0a1b2c3d-0000-4000-8000-0000000000d2"
const wakeTitle = "payment timed out after its 13:40 deploy"

function agentChat(messages: ReturnType<typeof chatMessage>[]) {
  return chatMessages(messages, { chat_id: chatId })
}

const mei = {
  kind: "user" as const,
  id: "u1",
  name: "Mei",
  label: "Mei",
  origin: null,
  client: null,
  run_id: null,
  acting_for: null,
  agent: null,
}

const watcher = {
  ...mei,
  name: "Checkout watcher",
  label: "Checkout watcher",
  agent: { kind: "saved" as const, name: "Checkout watcher", client: null },
}

function digestOf(root: string, runId: string, title: string) {
  return {
    replies: 2,
    last_reply_at: null,
    resolved_at: null,
    queued_turn: null,
    digest: {
      v: 1,
      root,
      run: { id: runId, state: "succeeded", result_kind: "answer" },
      answer: {
        title,
        leading_cause: "payment client timeouts began at 13:42",
      },
    },
  }
}

function pageRoutes(extra: Routes = {}): Routes {
  return {
    [`GET /saved-agents/${agentId}`]: savedAgent({
      runs: [],
      chat_id: chatId,
    }),
    [`GET /saved-agents/${agentId}/threads`]: {
      threads: [
        runThread({
          thread_id: wakeId,
          trigger_kind: "event",
          finding: { title: wakeTitle, no_incident: false },
        }),
        runThread({
          thread_id: runNowId,
          root_kind: "system",
          at: "2026-12-04T09:02:00Z",
          text: "Run now by Mei",
          by: "Mei",
          trigger_id: null,
          trigger_kind: null,
          run: { id: runNowRunId, state: "succeeded" },
          finding: { title: "Error rate unchanged", no_incident: true },
          replies: 0,
        }),
      ],
      next_cursor: null,
    },
    [`GET ${messagesPath}`]: agentChat([
      chatMessage({
        id: wakeId,
        kind: "wake",
        actor: watcher,
        body: "Deploy 2026.12.09-3 on payment",
        created_at: "2026-12-04T10:00:00Z",
        thread: digestOf(
          "Deploy 2026.12.09-3 on payment",
          wakeRunId,
          wakeTitle
        ),
      }),
      chatMessage({
        id: runNowId,
        kind: "system",
        body: "Run now by Mei",
        created_at: "2026-12-04T09:02:00Z",
        thread: digestOf("Run now by Mei", runNowRunId, "Error rate unchanged"),
      }),
    ]),
    "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    [`GET /observations/${observationId}`]: fixture(
      componentSchemas.ObservationEnvelope,
      {
        observation: {
          id: observationId,
          summary: "checkout 5xx has followed 3 payment deploys",
        },
      }
    ),
    ...extra,
  }
}

describe("Saved agent page", () => {
  it("draws the runs as the agent's chat with no tabs", async () => {
    app(`/agents/saved/${agentId}`, pageRoutes())
    const chat = await screen.findByRole("region", { name: "Conversation" })
    const rows = await within(chat).findAllByRole("article")
    expect(rows).toHaveLength(2)
    expect(screen.queryByRole("tab")).toBeNull()
    expect(rows[0]).toHaveTextContent("Mei")
    expect(rows[0]).toHaveTextContent("Run now")
    expect(rows[0]).not.toHaveTextContent("Run now by")
    expect(rows[1]).toHaveTextContent("Checkout watcher")
    expect(rows[1]).toHaveTextContent("Woke on")
    expect(rows[1]).toHaveTextContent("Deploy 2026.12.09-3 on payment")
    await waitFor(() => expect(rows[1]).toHaveTextContent("Event trigger"))
  })

  it("hangs each run below its message as a digest that opens the run with the panel", async () => {
    const { user, router } = app(`/agents/saved/${agentId}`, pageRoutes())
    const card = await screen.findByRole("link", {
      name: `Open thread: ${wakeTitle}`,
    })
    expect(card).toHaveAttribute(
      "href",
      `/agents/saved/${agentId}/runs/${wakeId}`
    )
    await user.click(card)
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(
        `/agents/saved/${agentId}/runs/${wakeId}`
      )
    })
    expect(
      await screen.findByRole("button", { name: "Observation panel, shown" })
    ).toBeInTheDocument()
    const panel = await screen.findByRole("complementary", {
      name: "Checkout watcher",
    })
    const current = await waitFor(() => {
      const found = panel.querySelector('[aria-current="true"]')
      expect(found).not.toBeNull()
      return found
    })
    expect(current).toHaveTextContent(wakeTitle)
  })

  it("shows the observation in the panel: the pattern, then a section per run, newest first", async () => {
    app(`/agents/saved/${agentId}`, pageRoutes())
    const panel = await screen.findByRole("complementary", {
      name: "Checkout watcher",
    })
    expect(await within(panel).findByText("Pattern")).toBeVisible()
    expect(
      within(panel).getByText("checkout 5xx has followed 3 payment deploys")
    ).toBeVisible()
    const titles = within(panel)
      .getAllByRole("heading", { level: 3 })
      .map((heading) => heading.textContent)
    expect(titles).toEqual([wakeTitle, "Error rate unchanged"])
    const open = within(panel).getAllByRole("link", { name: "Open run" })
    expect(open.map((link) => link.getAttribute("href"))).toEqual([
      `/agents/saved/${agentId}/runs/${wakeId}`,
      `/agents/saved/${agentId}/runs/${runNowId}`,
    ])
    expect(panel.querySelector('[aria-current="true"]')).toBeNull()
    expect(within(panel).getByText(/10:00 · Finding/)).toBeVisible()
    expect(within(panel).getByText(/09:02 · Nothing to report/)).toBeVisible()
  })

  it("shows and hides the panel from the top bar", async () => {
    const { user } = app(`/agents/saved/${agentId}`, pageRoutes())
    await screen.findByRole("complementary", { name: "Checkout watcher" })
    await user.click(
      screen.getByRole("button", { name: "Observation panel, shown" })
    )
    expect(
      screen.queryByRole("complementary", { name: "Checkout watcher" })
    ).toBeNull()
    expect(
      screen.getByRole("button", { name: "Observation panel, hidden" })
    ).toBeInTheDocument()
  })

  it("puts the state after the name, then Setup, Pause and Run now in the top bar", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      ...pageRoutes(),
      [`POST /saved-agents/${agentId}/pause`]: savedAgent({ state: "paused" }),
    })
    await screen.findByRole("region", { name: "Conversation" })
    expect(
      document.querySelector(
        '[data-slot="top-row-title"] [aria-label="Active"]'
      )
    ).not.toBeNull()
    expect(screen.getByRole("link", { name: "Setup" })).toHaveAttribute(
      "href",
      `/agents/saved/${agentId}/setup`
    )
    expect(
      screen.getByRole("button", { name: "Run Checkout watcher now" })
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Pause" }))
    await waitFor(() => {
      expect(calls("POST", `/saved-agents/${agentId}/pause`)).toHaveLength(1)
    })
  })

  it("opens the new thread when Run now is pressed", async () => {
    const { user, router } = app(`/agents/saved/${agentId}`, {
      ...pageRoutes(),
      [`POST /saved-agents/${agentId}/run`]: {
        run_id: runNowRunId,
        state: "queued",
        chat_id: chatId,
        thread_id: runNowId,
      },
    })
    await user.click(
      await screen.findByRole("button", { name: "Run Checkout watcher now" })
    )
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(
        `/agents/saved/${agentId}/runs/${runNowId}`
      )
    })
  })

  it("reads Everyone here with the agent as responder and asks at the top level", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      ...pageRoutes(),
      [`POST ${messagesPath}`]: fixture(componentSchemas.ChatPosted, {
        chat_id: chatId,
        message_id: "m9",
        thread_id: null,
        to: "agent",
        run: null,
        run_refusal: null,
        replayed: false,
        delivery: "run",
        agent: null,
      }),
    })
    const box = await screen.findByRole("textbox", {
      name: "Ask Checkout watcher, or write to everyone here",
    })
    const form = must(box.closest("form"))
    expect(form).toHaveTextContent("Checkout watcher")
    expect(form).toHaveTextContent("Everyone here")
    await user.type(box, "Is this the same pattern?{Enter}")
    await waitFor(() => expect(box).toHaveValue(""))
    const [sent] = calls("POST", messagesPath)
    expect(sent?.body).toMatchObject({ body: "Is this the same pattern?" })
    expect(sent?.body).not.toHaveProperty("thread_id")
    expect(sent?.body).not.toHaveProperty("kind")
  })

  it("says why a question was refused and keeps the text", async () => {
    const { user } = app(`/agents/saved/${agentId}`, {
      ...pageRoutes(),
      [`POST ${messagesPath}`]: () => problem(403, "forbidden"),
    })
    const box = await screen.findByRole("textbox", {
      name: "Ask Checkout watcher, or write to everyone here",
    })
    await user.type(box, "Hello")
    await user.click(screen.getByRole("button", { name: "Send" }))
    expect(await screen.findByRole("alert")).toBeInTheDocument()
    expect(box).toHaveValue("Hello")
  })

  it("offers no box to a viewer", async () => {
    app(`/agents/saved/${agentId}`, pageRoutes(), asRole("viewer"))
    await screen.findByRole("region", { name: "Conversation" })
    expect(
      screen.queryByRole("textbox", { name: /Ask Checkout watcher/ })
    ).toBeNull()
  })

  it("says it has not run yet when the chat is empty", async () => {
    app(`/agents/saved/${agentId}`, {
      ...pageRoutes(),
      [`GET ${messagesPath}`]: agentChat([]),
      [`GET /saved-agents/${agentId}/threads`]: {
        threads: [],
        next_cursor: null,
      },
    })
    expect(await screen.findByText("It has not run yet.")).toBeVisible()
  })

  it("puts no explanatory text around the composer", async () => {
    app(`/agents/saved/${agentId}`, pageRoutes())
    await screen.findByRole("textbox", {
      name: "Ask Checkout watcher, or write to everyone here",
    })
    const dock = must(document.querySelector('[data-slot="composer-dock"]'))
    expect(dock.querySelectorAll("p")).toHaveLength(0)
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

describe("Saved agent setup", () => {
  it("shows the agent's setup as cards", async () => {
    app(`/agents/saved/${agentId}/setup`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
      [`GET /saved-agents/${agentId}/triggers`]: { triggers: [] },
    })
    expect(
      await screen.findByText("Watch checkout for errors.")
    ).toBeInTheDocument()
    expect(screen.getByText("$1.50 a run")).toBeInTheDocument()
    expect(screen.getByText("$12.40 of $40.00")).toBeInTheDocument()
    expect(screen.getByText("query_range")).toBeInTheDocument()
    expect(
      screen.getByText("Every datasource its owner can read")
    ).toBeInTheDocument()
    expect(screen.getAllByText("Default model").length).toBeGreaterThan(0)
    expect(
      screen.getByRole("link", { name: "Checkout watcher" })
    ).toHaveAttribute("href", `/o/${observationId}`)
    expect(await screen.findByText(/Nothing wakes it yet/)).toBeInTheDocument()
  })

  it("pages through History and shows version 1 only at its end", async () => {
    const older = fixture(componentSchemas.SavedAgentVersion, {
      id: "0a1b2c3d-0000-4000-8000-0000000000f4",
      version: null,
      at: "2026-12-02T10:00:00Z",
      actor: { kind: "service_account", id: "k1", name: "Deploy bot" },
      changed: ["instructions"],
      before: null,
      after: null,
    })
    const { user, calls } = app(`/agents/saved/${agentId}/setup`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({ version: 3 }),
      [`GET /saved-agents/${agentId}/versions`]: (call: {
        search: URLSearchParams
      }) =>
        call.search.get("cursor") === "c2"
          ? { versions: [older], next_cursor: null, total_count: 2 }
          : {
              versions: [
                fixture(componentSchemas.SavedAgentVersion, {
                  id: "0a1b2c3d-0000-4000-8000-0000000000f3",
                  version: 3,
                  at: "2026-12-03T10:00:00Z",
                  actor: { kind: "user", id: "u2", name: "Grace Hopper" },
                  changed: ["model"],
                  before: null,
                  after: null,
                }),
              ],
              next_cursor: "c2",
              total_count: 2,
            },
    })
    const list = within(await screen.findByRole("list", { name: "Versions" }))
    expect(list.getAllByRole("listitem")).toHaveLength(1)
    expect(list.queryByText("Version 1")).toBeNull()
    await user.click(screen.getByRole("button", { name: "Show more" }))
    expect(await list.findByText("An earlier change")).toBeInTheDocument()
    expect(list.getByText("Version 1")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull()
    expect(
      calls("GET", `/saved-agents/${agentId}/versions`).map((call) =>
        call.search.get("cursor")
      )
    ).toEqual([null, "c2"])
  })

  it("lists the changes to the agent in History", async () => {
    const { calls } = app(`/agents/saved/${agentId}/setup`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({
        version: 3,
        created_at: "2026-12-01T10:00:00Z",
      }),
      [`GET /saved-agents/${agentId}/versions`]: {
        versions: [
          fixture(componentSchemas.SavedAgentVersion, {
            id: "0a1b2c3d-0000-4000-8000-0000000000f3",
            version: 3,
            at: "2026-12-03T10:00:00Z",
            actor: { kind: "user", id: "u2", name: "Grace Hopper" },
            changed: ["tell_user_ids", "tell_team_ids", "cost_cap_usd"],
            before: null,
            after: null,
          }),
          fixture(componentSchemas.SavedAgentVersion, {
            id: "0a1b2c3d-0000-4000-8000-0000000000f2",
            version: 2,
            at: "2026-12-02T10:00:00Z",
            actor: { kind: "user", id: "u1", name: "Ada Lovelace" },
            changed: ["triggers"],
            before: null,
            after: null,
          }),
        ],
        next_cursor: null,
        total_count: 2,
      },
    })
    const list = within(await screen.findByRole("list", { name: "Versions" }))
    const items = list.getAllByRole("listitem")
    expect(items.map((item) => item.textContent)).toEqual([
      expect.stringMatching(
        /Version 3by Grace Hopper.*Changed who it tells, budget$/
      ),
      expect.stringMatching(/Version 2by Ada Lovelace.*Changed triggers$/),
      expect.stringMatching(/Version 1by Ada Lovelace.*Created the agent$/),
    ])
    expect(calls("GET", `/saved-agents/${agentId}/versions`)).toHaveLength(1)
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
    expect(screen.getByLabelText("Stopped: owner lost access")).toBeVisible()
  })

  it("deletes the agent after a confirmation", async () => {
    const { user, calls, router } = app(`/agents/saved/${agentId}/setup`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
      [`GET /saved-agents/${agentId}/triggers`]: { triggers: [] },
      [`DELETE /saved-agents/${agentId}`]: null,
      "GET /saved-agents": {
        saved_agents: [],
        next_cursor: null,
        total_count: 0,
      },
    })
    await user.click(
      await screen.findByRole("button", { name: "Delete agent" })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete agent" })
    )
    await waitFor(() => {
      expect(calls("DELETE", `/saved-agents/${agentId}`)).toHaveLength(1)
      expect(router.state.location.pathname).toBe("/agents")
    })
  })
})

const editPath = `/agents/saved/${agentId}/edit`

describe("Saved agent form", () => {
  it("names the new agent page once in the top row", async () => {
    app("/agents/new")
    const breadcrumb = await screen.findByRole("navigation", {
      name: "Breadcrumb",
    })
    await waitFor(() =>
      expect(
        breadcrumb.querySelectorAll("[data-slot=top-row-title] [aria-current]")
      ).toHaveLength(1)
    )
  })

  it("refuses a run budget above the month's", async () => {
    const { user, calls } = app(editPath, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
    })
    const monthly = await screen.findByLabelText("Budget per month (USD)")
    await user.clear(monthly)
    await user.type(monthly, "0.5")
    await user.click(screen.getByRole("button", { name: "Save changes" }))
    expect(
      await screen.findByText(
        "The budget per run cannot be more than the budget per month."
      )
    ).toBeInTheDocument()
    expect(calls("PATCH", `/saved-agents/${agentId}`)).toHaveLength(0)
  })

  it("asks for a name before saving", async () => {
    const { user, calls } = app(editPath, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
    })
    const name = await screen.findByLabelText("Name")
    await user.clear(name)
    await user.click(screen.getByRole("button", { name: "Save changes" }))
    const message = await screen.findByText("Give the agent a name.")
    expect(name).toHaveAttribute("aria-invalid", "true")
    expect(name).toHaveAttribute("aria-describedby", message.id)
    await waitFor(() => {
      expect(name).toHaveFocus()
    })
    await user.type(name, "W")
    expect(screen.queryByText("Give the agent a name.")).toBeNull()
    expect(calls("PATCH", `/saved-agents/${agentId}`)).toHaveLength(0)
  })

  it("shows the server's reason when a save is refused", async () => {
    const { user } = app(editPath, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
      [`PATCH /saved-agents/${agentId}`]: problem(
        409,
        "saved_agent_name_taken",
        "Name taken"
      ),
    })
    await screen.findByLabelText("Name")
    await user.click(screen.getByRole("button", { name: "Save changes" }))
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
