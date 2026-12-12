import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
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

describe("Saved agent runs", () => {
  const threadsPath = `/saved-agents/${agentId}/threads`

  it("lists each run as a thread and each refused wake, and pages", async () => {
    const runNow = runThread({
      thread_id: "0a1b2c3d-0000-4000-8000-0000000000a2",
      root_kind: "system",
      text: "Run now by Priya",
      by: "Priya",
      trigger_id: null,
      trigger_kind: null,
      at: "2026-12-03T09:00:00Z",
      run: { id: "0a1b2c3d-0000-4000-8000-0000000000d2", state: "running" },
      finding: null,
      replies: 0,
    })
    const refused = runThread({
      kind: "not_woken",
      thread_id: null,
      firing_id: "0a1b2c3d-0000-4000-8000-0000000000f1",
      at: "2026-12-02T08:00:00Z",
      text: "scheduled every 10 minutes",
      by: null,
      reason: "paused_budget",
      reason_text: "The agent has used its monthly budget.",
      run: null,
      finding: null,
      replies: 0,
    })
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({ runs: [] }),
      [`GET ${threadsPath}`]: (call: { search: URLSearchParams }) =>
        call.search.get("cursor") === "c2"
          ? { threads: [refused], next_cursor: null }
          : { threads: [runThread(), runNow], next_cursor: "c2" },
    })
    const list = await screen.findByRole("list", { name: "Runs" })
    const runs = within(list)
    expect(await runs.findByText("Woke")).toBeInTheDocument()
    expect(
      runs.getByText("error_rate of checkout was 6.1, above 5")
    ).toBeInTheDocument()
    const finding = runs.getByRole("link", { name: /Checkout errors are up/ })
    expect(finding).toHaveTextContent("Answer")
    expect(finding).toHaveTextContent("2 replies")
    expect(runs.getByText("Run now by Priya")).toBeInTheDocument()
    expect(runs.getByRole("link", { name: /Working on it/ })).toHaveAttribute(
      "href",
      "/c/0a1b2c3d-0000-4000-8000-0000000000d2"
    )
    expect(list.querySelectorAll("[data-day]")).toHaveLength(2)
    await user.click(screen.getByRole("button", { name: "Show more" }))
    expect(
      await runs.findByText("Not woken: scheduled every 10 minutes")
    ).toBeInTheDocument()
    expect(
      runs.getByText("The agent has used its monthly budget.")
    ).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull()
    expect(
      calls("GET", threadsPath).map((call) => [
        call.search.get("show"),
        call.search.get("cursor"),
      ])
    ).toEqual([
      ["all", null],
      ["all", "c2"],
    ])
  })

  it("shows the runs to a viewer, who gets no runs on the agent", async () => {
    app(
      `/agents/saved/${agentId}`,
      {
        [`GET /saved-agents/${agentId}`]: savedAgent({
          runs: null,
          allowed_actions: [],
        }),
        [`GET ${threadsPath}`]: {
          threads: [
            runThread({
              finding: { title: "Checkout is fine", no_incident: true },
            }),
          ],
          next_cursor: null,
        },
      },
      asRole("viewer")
    )
    const link = await screen.findByRole("link", { name: /Checkout is fine/ })
    expect(link).toHaveTextContent("Nothing to report")
  })

  it("filters the runs and says when a filter has none", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({ runs: [] }),
      [`GET ${threadsPath}`]: (call: { search: URLSearchParams }) =>
        call.search.get("show") === "all"
          ? { threads: [runThread()], next_cursor: null }
          : { threads: [], next_cursor: null },
    })
    await screen.findByRole("link", { name: /Checkout errors are up/ })
    const filter = screen.getByRole("tablist", { name: "Show" })
    await user.click(within(filter).getByRole("tab", { name: "Answers" }))
    expect(
      await screen.findByText("No run has reported an answer yet.")
    ).toBeInTheDocument()
    await user.click(
      within(filter).getByRole("tab", { name: "Nothing to report" })
    )
    expect(
      await screen.findByText("No run has ended with nothing to report yet.")
    ).toBeInTheDocument()
    await user.click(within(filter).getByRole("tab", { name: "Not woken" }))
    expect(
      await screen.findByText("No wake has been refused.")
    ).toBeInTheDocument()
    expect(
      calls("GET", threadsPath).map((call) => call.search.get("show"))
    ).toEqual(["all", "findings", "quiet", "not_woken"])
  })

  it("says it has not run yet and lets the reader retry a failed load", async () => {
    let fail = true
    const { user } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({ runs: [] }),
      [`GET ${threadsPath}`]: () => {
        if (fail) {
          fail = false
          return problem(500, "internal")
        }
        return { threads: [], next_cursor: null }
      },
    })
    expect(
      await screen.findByText("Could not load the runs")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(await screen.findByText("It has not run yet.")).toBeInTheDocument()
  })
})

describe("Saved agent chat", () => {
  const chatId = "0a1b2c3d-0000-4000-8000-0000000000c9"
  const messagesPath = `/chats/${chatId}/messages`
  const person = {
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

  function chatMessage(patch: Record<string, unknown>) {
    return fixture(componentSchemas.ChatMessage, {
      actor: person,
      kind: "message",
      edited_at: null,
      context: [],
      run: null,
      thread: null,
      created_at: "2026-12-04T10:00:00Z",
      ...patch,
    })
  }

  function chatPage(
    messages: ReturnType<typeof chatMessage>[],
    next: string | null = null
  ) {
    return fixture(componentSchemas.ChatMessages, {
      chat_id: chatId,
      read_only: false,
      messages,
      next_cursor: next,
      total_count: messages.length,
    })
  }

  const routes = (extra: Routes = {}): Routes => ({
    [`GET /saved-agents/${agentId}`]: savedAgent({
      runs: [],
      chat_id: chatId,
    }),
    [`GET /saved-agents/${agentId}/threads`]: {
      threads: [],
      next_cursor: null,
    },
    "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    ...extra,
  })

  it("lists the questions and answers oldest first and leaves out wakes", async () => {
    app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([
          chatMessage({
            id: "0a1b2c3d-0000-4000-8000-000000000003",
            kind: "run",
            body: "Partly the same pattern.",
            created_at: "2026-12-04T10:02:00Z",
          }),
          chatMessage({
            id: "0a1b2c3d-0000-4000-8000-000000000002",
            kind: "wake",
            body: "Deploy woke it",
            created_at: "2026-12-04T10:01:00Z",
          }),
          chatMessage({
            id: "0a1b2c3d-0000-4000-8000-000000000001",
            kind: "message",
            body: "Is this the same as Tuesday?",
          }),
        ]),
      })
    )
    const list = await screen.findByRole("list", { name: "Chat" })
    const items = within(list)
      .getAllByRole("listitem")
      .filter((item) => !item.hasAttribute("data-day"))
    expect(items).toHaveLength(2)
    expect(items[0]).toHaveTextContent("Is this the same as Tuesday?")
    expect(items[1]).toHaveTextContent("Partly the same pattern.")
    expect(within(list).queryByText("Deploy woke it")).toBeNull()
  })

  it("pages back to earlier messages", async () => {
    const { user, calls } = app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: (call: { search: URLSearchParams }) =>
          call.search.get("cursor") === "older"
            ? chatPage([
                chatMessage({
                  id: "0a1b2c3d-0000-4000-8000-000000000001",
                  body: "First question",
                }),
              ])
            : chatPage(
                [
                  chatMessage({
                    id: "0a1b2c3d-0000-4000-8000-000000000002",
                    body: "Latest question",
                    created_at: "2026-12-04T11:00:00Z",
                  }),
                ],
                "older"
              ),
      })
    )
    await user.click(
      await screen.findByRole("button", { name: "Show earlier messages" })
    )
    expect(await screen.findByText("First question")).toBeInTheDocument()
    expect(screen.getByText("Latest question")).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Show earlier messages" })
    ).toBeNull()
    expect(
      calls("GET", messagesPath).map((call) => call.search.get("cursor"))
    ).toEqual([null, "older"])
  })

  it("asks a question at the top level with Enter and empties the box", async () => {
    const { user, calls } = app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([]),
        [`POST ${messagesPath}`]: fixture(componentSchemas.ChatPosted, {
          chat_id: chatId,
          thread_id: null,
          to: "agent",
          run: null,
          run_refusal: null,
        }),
      })
    )
    const box = await screen.findByRole("textbox", {
      name: "Ask about Checkout watcher's runs",
    })
    const send = screen.getByRole("button", { name: "Send" })
    expect(send).toHaveAttribute("aria-disabled", "true")
    await user.type(box, "Why did it wake?{Shift>}{Enter}{/Shift}Twice")
    expect(box).toHaveValue("Why did it wake?\nTwice")
    await user.keyboard("{Enter}")
    await waitFor(() => expect(box).toHaveValue(""))
    const [sent] = calls("POST", messagesPath)
    expect(sent?.body).toMatchObject({ body: "Why did it wake?\nTwice" })
    expect(sent?.body).not.toHaveProperty("thread_id")
  })

  it("says why a question was refused and keeps the text", async () => {
    const { user } = app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([]),
        [`POST ${messagesPath}`]: () => problem(403, "forbidden"),
      })
    )
    const box = await screen.findByRole("textbox", {
      name: "Ask about Checkout watcher's runs",
    })
    await user.type(box, "Hello")
    await user.click(screen.getByRole("button", { name: "Send" }))
    expect(await screen.findByRole("alert")).toBeInTheDocument()
    expect(box).toHaveValue("Hello")
  })

  it("renders a person's message as Markdown and an agent's as plain text with code spans", async () => {
    app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([
          chatMessage({
            id: "0a1b2c3d-0000-4000-8000-000000000002",
            kind: "run",
            body: "It was **the deploy** in `payment`",
            actor: { ...person, id: "u9", name: "Observer", run_id: runId },
            created_at: "2026-12-04T10:02:00Z",
          }),
          chatMessage({
            id: "0a1b2c3d-0000-4000-8000-000000000001",
            body: "Is it **the deploy**?",
          }),
        ]),
      })
    )
    const list = await screen.findByRole("list", { name: "Chat" })
    expect(within(list).getByText("the deploy").tagName).toBe("STRONG")
    expect(within(list).getByText("payment").tagName).toBe("CODE")
    expect(
      within(list).getByText(/It was \*\*the deploy\*\* in/)
    ).toBeInTheDocument()
  })

  it("explains why a question started no run and keeps one client id until it is sent", async () => {
    let posts = 0
    const { user, calls } = app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([]),
        [`POST ${messagesPath}`]: () => {
          posts += 1
          if (posts === 1) return problem(500, "internal")
          return fixture(componentSchemas.ChatPosted, {
            chat_id: chatId,
            thread_id: null,
            to: "agent",
            run: null,
            run_refusal: {
              code: "agent_paused",
              message: "Checkout watcher is paused, so nothing will answer.",
            },
          })
        },
      })
    )
    const box = await screen.findByRole("textbox", {
      name: "Ask about Checkout watcher's runs",
    })
    await user.type(box, "Why?")
    await user.click(screen.getByRole("button", { name: "Send" }))
    await screen.findByRole("alert")
    expect(box).toHaveValue("Why?")
    await user.click(screen.getByRole("button", { name: "Send" }))
    expect(
      await screen.findByText(
        "Checkout watcher is paused, so nothing will answer."
      )
    ).toBeInTheDocument()
    expect(box).toHaveValue("")
    const sent = calls("POST", messagesPath).map(
      (call) => (call.body as { client_id: string }).client_id
    )
    expect(sent).toHaveLength(2)
    expect(sent[0]).toBe(sent[1])
    await user.type(box, "Again")
    await user.click(screen.getByRole("button", { name: "Send" }))
    await waitFor(() => expect(calls("POST", messagesPath)).toHaveLength(3))
    const third = calls("POST", messagesPath)[2]?.body as { client_id: string }
    expect(third.client_id).not.toBe(sent[0])
  })

  it("keeps what was typed after the question was sent", async () => {
    let release = () => {}
    const { user, calls } = app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET ${messagesPath}`]: chatPage([]),
        [`POST ${messagesPath}`]: async () => {
          await new Promise<void>((resolve) => {
            release = resolve
          })
          return fixture(componentSchemas.ChatPosted, {
            chat_id: chatId,
            thread_id: null,
            to: "agent",
            run: null,
            run_refusal: null,
          })
        },
      })
    )
    const box = await screen.findByRole("textbox", {
      name: "Ask about Checkout watcher's runs",
    })
    await user.type(box, "First")
    await user.click(screen.getByRole("button", { name: "Send" }))
    await waitFor(() => expect(calls("POST", messagesPath)).toHaveLength(1))
    await user.type(box, " and more")
    release()
    await waitFor(() => expect(box).toHaveValue("First and more"))
  })

  it("offers no box to a viewer or on an agent that answers through its own runs", async () => {
    app(
      `/agents/saved/${agentId}`,
      routes({ [`GET ${messagesPath}`]: chatPage([]) }),
      asRole("viewer")
    )
    await screen.findByText(
      "No questions yet. Ask about what this agent has found."
    )
    expect(screen.queryByRole("textbox", { name: /Ask about/ })).toBeNull()
  })

  it("offers no box on an A2A agent", async () => {
    app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET /saved-agents/${agentId}`]: savedAgent({
          runs: [],
          chat_id: chatId,
          protocol: "a2a",
        }),
        [`GET ${messagesPath}`]: chatPage([]),
      })
    )
    await screen.findByText(
      "No questions yet. Ask about what this agent has found."
    )
    expect(screen.queryByRole("textbox", { name: /Ask about/ })).toBeNull()
  })

  it("shows no chat for an agent that has none", async () => {
    app(
      `/agents/saved/${agentId}`,
      routes({
        [`GET /saved-agents/${agentId}`]: savedAgent({ runs: [] }),
      })
    )
    await screen.findByRole("tab", { name: /Runs/ })
    await screen.findByText("It has not run yet.")
    expect(screen.queryByRole("region", { name: "Chat" })).toBeNull()
  })
})

describe("An A2A agent's question", () => {
  const chatId = "0a1b2c3d-0000-4000-8000-0000000000c9"
  const threadId = "0a1b2c3d-0000-4000-8000-0000000000a7"
  const messagesPath = `/chats/${chatId}/messages`

  function asking(actions: string[]) {
    const emptyChat = fixture(componentSchemas.ChatMessages, {
      chat_id: chatId,
      read_only: false,
      messages: [],
      next_cursor: null,
      total_count: 0,
    })
    return {
      [`GET /saved-agents/${agentId}`]: savedAgent({
        runs: [],
        chat_id: chatId,
        protocol: "a2a",
        allowed_actions: actions,
      }),
      [`GET /saved-agents/${agentId}/threads`]: {
        threads: [
          runThread({
            thread_id: threadId,
            root_kind: "system",
            text: "Run now by Priya",
            by: "Priya",
            trigger_id: null,
            trigger_kind: null,
            run: { id: runId, state: "input_required" },
            finding: null,
            replies: 1,
            question: "Which region should I look at?",
          }),
        ],
        next_cursor: null,
      },
      [`GET ${messagesPath}`]: emptyChat,
    }
  }

  it("shows the question and takes the answer in its thread from someone who may run the agent", async () => {
    const { user, calls } = app(`/agents/saved/${agentId}`, {
      ...asking(["update", "pause", "run", "delete"]),
      [`POST ${messagesPath}`]: fixture(componentSchemas.ChatPosted, {
        chat_id: chatId,
        thread_id: threadId,
        to: "agent",
        run: null,
        run_refusal: null,
      }),
    })
    expect(
      await screen.findByText("Which region should I look at?")
    ).toBeInTheDocument()
    const link = screen.getByRole("link", { name: /Waiting for/ })
    expect(link).toHaveTextContent("Waiting for input")
    const box = await screen.findByRole("textbox", {
      name: "Answer Checkout watcher's question",
    })
    const send = screen.getByRole("button", { name: "Send answer" })
    expect(send).toHaveAttribute("aria-disabled", "true")
    await user.type(box, "eu-west")
    await user.click(send)
    await waitFor(() => expect(calls("POST", messagesPath)).toHaveLength(1))
    const [sent] = calls("POST", messagesPath)
    expect(sent?.body).toMatchObject({ body: "eu-west", thread_id: threadId })
    await waitFor(() => expect(box).toHaveValue(""))
  })

  it("shows the question without a box to someone who may not run the agent", async () => {
    app(`/agents/saved/${agentId}`, asking(["update"]))
    expect(
      await screen.findByText("Which region should I look at?")
    ).toBeInTheDocument()
    expect(
      screen.queryByRole("textbox", { name: /Answer .* question/ })
    ).toBeNull()
    expect(screen.queryByRole("button", { name: "Send answer" })).toBeNull()
  })

  it("shows no question once the run is no longer waiting", async () => {
    app(`/agents/saved/${agentId}`, {
      ...asking(["update", "run"]),
      [`GET /saved-agents/${agentId}/threads`]: {
        threads: [runThread({ question: null })],
        next_cursor: null,
      },
    })
    await screen.findByRole("list", { name: "Runs" })
    expect(screen.queryByText(/asked$/)).toBeNull()
    expect(
      screen.queryByRole("textbox", { name: /Answer .* question/ })
    ).toBeNull()
  })
})

describe("Saved agent page", () => {
  it("shows the agent's facts, its runs and its actions", async () => {
    const { user, calls, router } = app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: savedAgent({ version: 3, runs: [] }),
      [`GET /saved-agents/${agentId}/threads`]: {
        threads: [runThread()],
        next_cursor: null,
      },
      [`POST /saved-agents/${agentId}/pause`]: savedAgent({ state: "paused" }),
    })
    expect(
      await screen.findByRole("heading", { name: "Checkout watcher" })
    ).toBeInTheDocument()
    expect(screen.getByText("Acts as Ada Lovelace")).toBeInTheDocument()
    expect(screen.getByText("Version 3")).toBeInTheDocument()
    expect(screen.getByRole("tab", { name: "Runs" })).toHaveAttribute(
      "aria-selected",
      "true"
    )
    expect(
      await screen.findByRole("link", { name: /Checkout errors are up/ })
    ).toHaveAttribute("href", `/c/${runId}`)
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull()
    await user.click(screen.getByRole("button", { name: "Pause" }))
    await waitFor(() => {
      expect(calls("POST", `/saved-agents/${agentId}/pause`)).toHaveLength(1)
    })
    await user.click(screen.getByRole("tab", { name: "Setup" }))
    await waitFor(() => {
      expect(router.state.location.search).toEqual({ tab: "setup" })
    })
  })

  it("shows the agent's setup as cards", async () => {
    app(`/agents/saved/${agentId}?tab=setup`, {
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

  it("opens Runs for an unknown tab", async () => {
    const { router } = app(`/agents/saved/${agentId}?tab=bogus`, {
      [`GET /saved-agents/${agentId}`]: savedAgent(),
    })
    await screen.findByRole("heading", { name: "Checkout watcher" })
    await waitFor(() => {
      expect(screen.getByRole("tab", { name: "Runs" })).toHaveAttribute(
        "aria-selected",
        "true"
      )
    })
    expect(router.state.location.search).not.toHaveProperty("tab", "bogus")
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
    const { user, calls } = app(`/agents/saved/${agentId}?tab=history`, {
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
    const { calls } = app(`/agents/saved/${agentId}?tab=history`, {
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
    expect(
      screen.getAllByText("Stopped: owner lost access").length
    ).toBeGreaterThan(0)
  })

  it("deletes the agent after a confirmation", async () => {
    const { user, calls, router } = app(`/agents/saved/${agentId}?tab=setup`, {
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

  it("says when the agent is not found", async () => {
    app(`/agents/saved/${agentId}`, {
      [`GET /saved-agents/${agentId}`]: problem(404, "not_found", "Not found"),
    })
    expect(
      await screen.findByRole("heading", { name: "Saved agent not found" })
    ).toBeInTheDocument()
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
