import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000c1"
const otherId = "0a1b2c3d-0000-4000-8000-0000000000c2"

const rule = {
  kind: "rule",
  rule: {
    datasource_uid: "prom",
    signal: "error_rate",
    service: "checkout",
    comparison: "above",
    threshold: 2,
    hold_seconds: 300,
  },
  cooldown_seconds: 1800,
} as const

function draft(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgentDraft, {
    number: 1,
    name: "Checkout watcher",
    instructions: "Watch checkout for 5xx errors.",
    datasource_uids: ["prom"],
    folder_ids: [],
    tools: ["query_range"],
    triggers: [rule],
    cost_cap_usd: 1.5,
    monthly_cap_usd: 40,
    acts_as: { kind: "user", id: "u1", name: "Ada Lovelace" },
    writes_to: { observation_title: "Checkout watcher" },
    changed: [],
    left_out: [],
    ...patch,
  })
}

function answer(made: ReturnType<typeof draft> | null) {
  return Response.json(
    fixture(componentSchemas.SavedAgentDraftResult, {
      draft: made,
      existing: [],
    })
  )
}

function backtest(patch: Record<string, unknown> = {}) {
  return Response.json(
    fixture(componentSchemas.SavedAgentTriggerBacktest, {
      kind: "rule",
      matching: 3,
      would_wake: 3,
      truncated: false,
      no_data: false,
      series: [],
      threshold: 2,
      estimated_spend_usd: null,
      upper_bound_spend_usd: 4.5,
      ...patch,
    })
  )
}

function agentInfo(available: boolean) {
  return fixture(componentSchemas.AgentInfo, { available })
}

const savedAgent = fixture(componentSchemas.SavedAgent, {
  id: agentId,
  name: "Checkout watcher",
  owner: { kind: "user", id: "u1", name: "Ada Lovelace" },
  tell: { users: [], teams: [] },
  runs: null,
  allowed_actions: ["update"],
})

function app(url: string, routes: Routes = {}, role = asRole("editor")) {
  return renderApp(url, {
    principal: role,
    routes: {
      "GET /saved-agent-tools": { tools: [] },
      "GET /datasources": pageOf("datasources", [
        fixture(componentSchemas.DatasourceStatus, {
          uid: "prom",
          name: "Prometheus prod",
          type: "prometheus",
        }),
      ]),
      "POST /saved-agents/backtest": backtest(),
      "GET /agent": Response.json(agentInfo(true)),
      ...routes,
    },
  })
}

async function describeIt(
  user: ReturnType<typeof app>["user"],
  request: string
) {
  await user.type(await screen.findByLabelText("Describe the agent"), request)
  await user.click(screen.getByRole("button", { name: "Draft the agent" }))
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Describe on the new agent page", () => {
  it("starts in Describe, shows the draft and saves nothing", async () => {
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    expect(
      await screen.findByRole("button", { name: "Describe" })
    ).toHaveAttribute("aria-pressed", "true")
    await describeIt(user, "Watch checkout for 5xx errors")

    const card = await screen.findByRole("region", { name: "Agent draft 1" })
    expect(within(card).getByText("Checkout watcher")).toBeInTheDocument()
    expect(within(card).getByText("Ada Lovelace")).toBeInTheDocument()
    expect(within(card).getByText("Prometheus prod")).toBeInTheDocument()
    expect(
      within(card).getAllByText("Error rate of checkout above 2% for 5 minutes")
    ).toHaveLength(2)
    expect(
      within(card).getByText(/Its own observation, Checkout watcher/)
    ).toBeInTheDocument()
    expect(
      within(card).getByText(/\$1\.50 a run, \$40\.00 a month/)
    ).toBeVisible()
    expect(
      within(card).getByText(
        "Only tools and datasources you can use were picked."
      )
    ).toBeInTheDocument()
    expect(must(calls("POST", "/saved-agents/draft")[0]).body).toEqual({
      request: "Watch checkout for 5xx errors",
    })
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
  })

  it("replays each rule over seven days without starting a run", async () => {
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    expect(
      await screen.findByText(
        "Would have woken the agent 3 times in the last 7 days."
      )
    ).toBeInTheDocument()
    expect(must(calls("POST", "/saved-agents/backtest")[0]).body).toEqual({
      trigger: rule,
      datasource_uids: ["prom"],
      cost_cap_usd: 1.5,
    })
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
    expect(calls("POST", "/observe/requests")).toHaveLength(0)
  })

  it("says so when a rule cannot be replayed", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
      "POST /saved-agents/backtest": problem(
        422,
        "invalid_trigger",
        "The rule could not be read"
      ),
    })
    await describeIt(user, "Watch checkout")
    expect(
      await screen.findByText(/Could not replay this trigger/)
    ).toBeInTheDocument()
  })

  it("sends the draft back with a change and names what moved", async () => {
    const replies = [
      answer(draft()),
      answer(
        draft({
          number: 2,
          changed: ["triggers"],
          triggers: [{ ...rule, rule: { ...rule.rule, threshold: 3 } }],
        })
      ),
    ]
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": () => replies.shift(),
    })
    await describeIt(user, "Watch checkout")
    await screen.findByRole("region", { name: "Agent draft 1" })
    await user.type(
      screen.getByLabelText("Ask for a change"),
      "Only wake at 3%"
    )
    await user.click(screen.getByRole("button", { name: "Ask for the change" }))

    const card = await screen.findByRole("region", { name: "Agent draft 2" })
    expect(within(card).getByText("Changed: triggers")).toBeInTheDocument()
    expect(
      within(card).getAllByText("Error rate of checkout above 3% for 5 minutes")
    ).toHaveLength(2)
    expect(screen.getByText("Draft 1: Checkout watcher")).toBeInTheDocument()
    expect(must(calls("POST", "/saved-agents/draft")[1]).body).toMatchObject({
      request: "Only wake at 3%",
      previous: { number: 1, name: "Checkout watcher" },
    })
  })

  it("saves the agent and its triggers through create", async () => {
    const { user, calls, router } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
      "POST /saved-agents": savedAgent,
      [`GET /saved-agents/${agentId}`]: savedAgent,
    })
    await describeIt(user, "Watch checkout")
    await user.click(await screen.findByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).toMatchObject({
      name: "Checkout watcher",
      instructions: "Watch checkout for 5xx errors.",
      datasource_uids: ["prom"],
      tools: ["query_range"],
      cost_cap_usd: 1.5,
      monthly_cap_usd: 40,
      triggers: [rule],
    })
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/agents/saved/${agentId}`)
    })
  })

  it("shows why a save was refused and keeps the draft", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
      "POST /saved-agents": problem(409, "saved_agent_name_taken", "Taken"),
    })
    await describeIt(user, "Watch checkout")
    await user.click(await screen.findByRole("button", { name: "Save agent" }))
    expect(
      await screen.findByText("Another saved agent already has this name.")
    ).toBeInTheDocument()
    expect(
      screen.getByRole("region", { name: "Agent draft 1" })
    ).toBeInTheDocument()
  })

  it("opens the form filled in Manual and saves its triggers", async () => {
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
      "POST /saved-agents": savedAgent,
      [`GET /saved-agents/${agentId}`]: savedAgent,
    })
    await describeIt(user, "Watch checkout")
    await user.click(
      await screen.findByRole("button", { name: "Edit in Manual" })
    )
    expect(await screen.findByLabelText("Name")).toHaveValue("Checkout watcher")
    expect(
      screen.getByLabelText("What to watch and when to report")
    ).toHaveValue("Watch checkout for 5xx errors.")
    expect(screen.getByLabelText("Budget per run (USD)")).toHaveValue("1.5")
    expect(screen.getByLabelText("Budget per month (USD)")).toHaveValue("40")
    const datasources = await screen.findByRole("list", { name: "Datasources" })
    expect(
      await within(datasources).findByRole("checkbox", {
        name: /Prometheus prod/,
      })
    ).toBeChecked()
    expect(
      screen
        .getAllByText("Error rate of checkout above 2% for 5 minutes")
        .at(-1)
    ).toBeVisible()

    await user.click(screen.getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).toMatchObject({
      name: "Checkout watcher",
      triggers: [rule],
    })
  })

  it("lets Manual remove a carried trigger and refuses one whose datasource was dropped", async () => {
    const { user, calls } = app("/agents/new", {
      "GET /datasources": pageOf(
        "datasources",
        ["prom", "loki"].map((uid) =>
          fixture(componentSchemas.DatasourceStatus, {
            uid,
            name: uid === "prom" ? "Prometheus prod" : "Loki prod",
            type: uid === "prom" ? "prometheus" : "loki",
          })
        )
      ),
      "POST /saved-agents/draft": answer(draft()),
      "POST /saved-agents": savedAgent,
      [`GET /saved-agents/${agentId}`]: savedAgent,
    })
    await describeIt(user, "Watch checkout")
    await user.click(
      await screen.findByRole("button", { name: "Edit in Manual" })
    )
    const datasources = await screen.findByRole("list", { name: "Datasources" })
    const prometheus = await within(datasources).findByRole("checkbox", {
      name: /Prometheus prod/,
    })
    await user.click(prometheus)
    await user.click(
      within(datasources).getByRole("checkbox", { name: /Loki prod/ })
    )
    await user.click(screen.getByRole("button", { name: "Save agent" }))
    expect(
      await screen.findByText(
        "A trigger from your draft reads a datasource this agent does not read. Remove it or add the datasource."
      )
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        "It reads prom, which this agent does not read. Remove it or add that datasource."
      )
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents")).toHaveLength(0)

    await user.click(screen.getByRole("button", { name: "Remove trigger 1" }))
    expect(screen.queryByText(/It reads prom/)).toBeNull()
    await user.click(screen.getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).not.toHaveProperty(
      "triggers"
    )
  })

  it("keeps the draft when the person looks at Manual and comes back", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    await screen.findByRole("region", { name: "Agent draft 1" })
    await user.click(screen.getByRole("button", { name: "Manual" }))
    await user.click(screen.getByRole("button", { name: "Describe" }))
    expect(
      screen.getByRole("region", { name: "Agent draft 1" })
    ).toBeInTheDocument()
  })

  it("discards the draft", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    await user.click(await screen.findByRole("button", { name: "Discard" }))
    expect(screen.queryByRole("region", { name: "Agent draft 1" })).toBeNull()
    expect(screen.getByLabelText("Describe the agent")).toBeInTheDocument()
  })

  it("names what it left out", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(
        draft({ left_out: ["datasource secret", "tool create_dashboard"] })
      ),
    })
    await describeIt(user, "Watch checkout")
    expect(
      await screen.findByText(
        "Left out, because you cannot use it: datasource secret, tool create_dashboard."
      )
    ).toBeInTheDocument()
  })

  it("shows a saved agent that already watches this and builds a new one only when asked", async () => {
    const replies = [
      Response.json(
        fixture(componentSchemas.SavedAgentDraftResult, {
          draft: null,
          existing: [
            {
              id: otherId,
              name: "Checkout health",
              state: "active",
              trigger_kind: "rule",
            },
          ],
        })
      ),
      answer(draft()),
    ]
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": () => replies.shift(),
    })
    await describeIt(user, "Watch checkout")
    const existing = await screen.findByRole("region", {
      name: "Saved agents that already watch this",
    })
    expect(
      within(existing).getByRole("link", { name: "Checkout health" })
    ).toHaveAttribute("href", `/agents/saved/${otherId}`)
    expect(screen.queryByRole("region", { name: "Agent draft 1" })).toBeNull()

    await user.click(
      within(existing).getByRole("button", { name: "Build a new one anyway" })
    )
    expect(
      await screen.findByRole("region", { name: "Agent draft 1" })
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft").map((c) => c.body)).toEqual([
      { request: "Watch checkout" },
      { request: "Watch checkout", build_new: true },
    ])
  })

  it("keeps the build-new choice with the draft, so a change is not checked again, and sends it with the create", async () => {
    const existingResult = Response.json(
      fixture(componentSchemas.SavedAgentDraftResult, {
        draft: null,
        existing: [
          {
            id: otherId,
            name: "Checkout health",
            state: "active",
            trigger_kind: "rule",
          },
        ],
      })
    )
    const replies = [
      existingResult,
      answer(draft({ build_new: true })),
      answer(draft({ number: 2, build_new: true, changed: ["budget"] })),
    ]
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": () => replies.shift(),
      "POST /saved-agents": savedAgent,
      [`GET /saved-agents/${agentId}`]: savedAgent,
    })
    await describeIt(user, "Watch checkout")
    await user.click(
      await screen.findByRole("button", { name: "Build a new one anyway" })
    )
    await screen.findByRole("region", { name: "Agent draft 1" })
    await user.type(screen.getByLabelText("Ask for a change"), "Spend less")
    await user.click(screen.getByRole("button", { name: "Ask for the change" }))
    await screen.findByRole("region", { name: "Agent draft 2" })

    const sent = calls("POST", "/saved-agents/draft").map((c) => c.body)
    expect(sent[2]).toMatchObject({
      request: "Spend less",
      previous: { build_new: true },
    })
    expect(sent[2]).not.toHaveProperty("build_new")

    await user.click(screen.getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).toMatchObject({
      build_new: true,
    })
  })

  it("shows the reason when the request cannot become an agent", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": problem(
        422,
        "cannot_draft",
        "Nothing here says what to watch."
      ),
    })
    await describeIt(user, "hi")
    expect(
      await screen.findByText("Nothing here says what to watch.")
    ).toBeInTheDocument()
    expect(screen.queryByRole("region", { name: /Agent draft/ })).toBeNull()
  })

  it("shows the composer's no-model note instead of a composer when no model is connected", async () => {
    app("/agents/new", { "GET /agent": Response.json(agentInfo(false)) })
    expect(
      await screen.findByText("No model is connected to this server.")
    ).toBeInTheDocument()
    expect(screen.queryByLabelText("Describe the agent")).toBeNull()
  })

  it("holds the send button while the agent is still loading", async () => {
    app("/agents/new", {
      "GET /agent": () => new Promise<Response>(() => undefined),
    })
    expect(
      await screen.findByRole("button", { name: "Draft the agent" })
    ).toHaveAttribute("aria-disabled", "true")
    expect(screen.getByText("Sending when the agent is ready")).toBeVisible()
  })

  it("says the agent could not be reached and sends nothing", async () => {
    const { user, calls } = app("/agents/new", {
      "GET /agent": problem(500, "internal", "boom"),
    })
    await user.type(await screen.findByLabelText("Describe the agent"), "Watch")
    await user.click(screen.getByRole("button", { name: "Draft the agent" }))
    expect(
      await screen.findByText(/Could not reach the agent, so nothing was sent/)
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft")).toHaveLength(0)
  })

  it("points to Manual when the server has no model", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": problem(
        503,
        "agent_unavailable",
        "No model is configured on this server, so Ask is off."
      ),
    })
    await describeIt(user, "Watch checkout")
    expect(
      await screen.findByText(
        "No model is configured on this server, so Describe is off. Use Manual instead."
      )
    ).toBeInTheDocument()
  })

  it("asks for a request before it drafts and offers examples", async () => {
    const { user, calls } = app("/agents/new")
    await user.click(
      await screen.findByRole("button", { name: "Draft the agent" })
    )
    expect(
      await screen.findByText("Say what the agent should watch first.")
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft")).toHaveLength(0)
    await user.click(
      screen.getByRole("button", { name: /After every deploy to payment/ })
    )
    expect(screen.getByLabelText("Describe the agent")).toHaveValue(
      "After every deploy to payment, compare p99 and error rate with the hour before"
    )
  })
})

describe("Describe on the Studio home", () => {
  function listedOf(kinds: readonly ("builtin" | "saved")[]) {
    return {
      agents: kinds.map((kind) =>
        fixture(componentSchemas.AgentListItem, {
          id: kind === "builtin" ? "observe" : agentId,
          kind,
          name: kind === "builtin" ? "Observer" : "Checkout watcher",
          state: "active",
        })
      ),
      total_count: kinds.length,
    }
  }

  it("drafts on the new agent page from the empty Studio", async () => {
    const { user, calls, router } = app("/agents", {
      "GET /agents": listedOf(["builtin"]),
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/agents/new")
    })
    expect(
      await screen.findByRole("region", { name: "Agent draft 1" })
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft")).toHaveLength(1)
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
  })

  it("keeps the handed request when its draft fails", async () => {
    const { user, router } = app("/agents", {
      "GET /agents": listedOf(["builtin"]),
      "POST /saved-agents/draft": problem(500, "internal", "Down"),
    })
    await describeIt(user, "Watch checkout")
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/agents/new")
    })
    await waitFor(() => {
      expect(screen.getByLabelText("Describe the agent")).toHaveValue(
        "Watch checkout"
      )
    })
    expect(screen.getByRole("alert")).toBeInTheDocument()
  })

  it("asks for a request before leaving the empty Studio", async () => {
    const { user, calls, router } = app("/agents", {
      "GET /agents": listedOf(["builtin"]),
    })
    await user.click(
      await screen.findByRole("button", { name: "Draft the agent" })
    )
    expect(
      await screen.findByText("Say what the agent should watch first.")
    ).toBeInTheDocument()
    expect(router.state.location.pathname).toBe("/agents")
    expect(calls("POST", "/saved-agents/draft")).toHaveLength(0)
  })

  it("shows no composer once an agent is saved", async () => {
    app("/agents", {
      "GET /agents": listedOf(["builtin", "saved"]),
      "GET /saved-agents": {
        saved_agents: [savedAgent],
        next_cursor: null,
        total_count: 1,
      },
    })
    await screen.findByRole("grid", { name: "Agents" })
    expect(screen.queryByLabelText("Describe the agent")).toBeNull()
  })

  it("shows a Viewer no composer", async () => {
    app("/agents", { "GET /agents": listedOf(["builtin"]) }, asRole("viewer"))
    await screen.findByRole("grid", { name: "Agents" })
    expect(screen.queryByLabelText("Describe the agent")).toBeNull()
  })
})
