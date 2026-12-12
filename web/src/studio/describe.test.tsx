import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000c1"
const otherId = "0a1b2c3d-0000-4000-8000-0000000000c2"
const runId = "0a1b2c3d-0000-4000-8000-0000000000d1"
const teamId = "0a1b2c3d-0000-4000-8000-0000000000e1"
const you = { kind: "user", id: "u1", name: "Ada Lovelace" }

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
    run_id: runId,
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
      from: "2026-11-27T10:00:00Z",
      to: "2026-12-04T10:00:00Z",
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

function draftPanel(name: string) {
  return screen.findByRole("complementary", { name })
}

describe("Describe on the new agent page", () => {
  it("shows every row as not set until the first draft, then the draft, and saves nothing", async () => {
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    const empty = await draftPanel("New agent")
    expect(within(empty).getAllByText("Not set")).toHaveLength(6)
    expect(within(empty).getByText("No triggers yet")).toBeInTheDocument()
    expect(
      within(empty).getByRole("button", { name: "Save agent" })
    ).toBeDisabled()
    expect(within(empty).queryByRole("button", { name: "Discard" })).toBeNull()
    await describeIt(user, "Watch checkout for 5xx errors")

    const panel = await draftPanel("Checkout watcher")
    expect(within(panel).getByText("Draft 1 · not saved")).toBeInTheDocument()
    expect(
      within(panel).getByText("Watch checkout for 5xx errors.")
    ).toBeInTheDocument()
    expect(within(panel).getByText("Prometheus prod")).toBeInTheDocument()
    expect(within(panel).getByText("query_range")).toBeInTheDocument()
    expect(
      within(panel).getByText("Error rate of checkout above 2% for 5 minutes")
    ).toBeInTheDocument()
    expect(
      within(panel).getByText(/\$1\.50 a run, \$40\.00 a month/)
    ).toBeVisible()
    expect(within(panel).queryByText("Not set")).toBeNull()
    expect(screen.getByText("Drafted Checkout watcher.")).toBeInTheDocument()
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
      await screen.findByText("3 wakes in 7 days · up to $4.50")
    ).toBeInTheDocument()
    const sent = must(calls("POST", "/saved-agents/backtest")[0])
    expect(sent.body).toEqual({
      trigger: rule,
      datasource_uids: ["prom"],
      cost_cap_usd: 1.5,
    })
    expect(sent.search.get("window_seconds")).toBe("604800")
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
    expect(calls("POST", "/observe/requests")).toHaveLength(0)
  })

  it("re-runs every trigger's backtest over the picked range", async () => {
    const { user, calls } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    const panel = await draftPanel("Checkout watcher")
    await within(panel).findByText("3 wakes in 7 days · up to $4.50")
    await user.click(
      within(panel).getByRole("combobox", { name: "Backtest range" })
    )
    await user.click(
      await screen.findByRole("option", { name: "Last 30 days" })
    )
    expect(calls("POST", "/saved-agents/backtest")).toHaveLength(1)
    await user.click(within(panel).getByRole("button", { name: "Backtest" }))
    await waitFor(() => {
      expect(
        calls("POST", "/saved-agents/backtest").map((c) =>
          c.search.get("window_seconds")
        )
      ).toEqual(["604800", "2592000"])
    })
    await waitFor(() => {
      expect(
        within(panel).getByRole("button", { name: "Backtest" })
      ).toBeEnabled()
    })
    await user.click(within(panel).getByRole("button", { name: "Backtest" }))
    await waitFor(() => {
      expect(
        calls("POST", "/saved-agents/backtest").map((c) =>
          c.search.get("window_seconds")
        )
      ).toEqual(["604800", "2592000", "2592000"])
    })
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
    await screen.findByText("Draft 1 · not saved")
    await user.type(
      screen.getByLabelText("Ask for a change"),
      "Only wake at 3%"
    )
    await user.click(screen.getByRole("button", { name: "Ask for the change" }))

    await screen.findByText("Draft 2 · not saved")
    const panel = await draftPanel("Checkout watcher")
    expect(
      within(panel).getByText("Error rate of checkout above 3% for 5 minutes")
    ).toBeInTheDocument()
    expect(screen.getByText("Drafted Checkout watcher.")).toBeInTheDocument()
    expect(
      screen.getByText("Made draft 2. Changed: triggers.")
    ).toBeInTheDocument()
    expect(must(calls("POST", "/saved-agents/draft")[1]).body).toMatchObject({
      request: "Only wake at 3%",
      previous: { number: 1, name: "Checkout watcher" },
    })
  })

  it("saves the stored draft through create, by its run", async () => {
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
    expect(must(calls("POST", "/saved-agents")[0]).body).toEqual({
      draft_run_id: runId,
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
    expect(screen.getByText("Draft 1 · not saved")).toBeInTheDocument()
  })

  it("discards the draft", async () => {
    const { user } = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
    })
    await describeIt(user, "Watch checkout")
    await user.click(await screen.findByRole("button", { name: "Discard" }))
    const panel = await draftPanel("New agent")
    expect(within(panel).getAllByText("Not set")).toHaveLength(6)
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
        "Left out: datasource secret, tool create_dashboard"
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
    expect(screen.queryByText("Draft 1 · not saved")).toBeNull()

    await user.click(
      within(existing).getByRole("button", { name: "Build a new one anyway" })
    )
    expect(await screen.findByText("Draft 1 · not saved")).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft").map((c) => c.body)).toEqual([
      { request: "Watch checkout" },
      { request: "Watch checkout", build_new: true },
    ])
  })

  it("keeps the build-new choice with the draft, so a change is not checked again", async () => {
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
    })
    await describeIt(user, "Watch checkout")
    await user.click(
      await screen.findByRole("button", { name: "Build a new one anyway" })
    )
    await screen.findByText("Draft 1 · not saved")
    await user.type(screen.getByLabelText("Ask for a change"), "Spend less")
    await user.click(screen.getByRole("button", { name: "Ask for the change" }))
    await screen.findByText("Draft 2 · not saved")

    const sent = calls("POST", "/saved-agents/draft").map((c) => c.body)
    expect(sent[2]).toMatchObject({
      request: "Spend less",
      previous: { build_new: true },
    })
    expect(sent[2]).not.toHaveProperty("build_new")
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
    expect(screen.queryByText(/not saved/)).toBeNull()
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

  it("says Observer cannot draft when the server has no model", async () => {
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
        "No model is configured on this server, so Observer cannot draft an agent."
      )
    ).toBeInTheDocument()
  })

  it("asks for a request before it drafts and offers starters", async () => {
    const { user, calls } = app("/agents/new")
    await user.click(
      await screen.findByRole("button", { name: "Draft the agent" })
    )
    expect(
      await screen.findByText("Say what the agent should watch first.")
    ).toBeInTheDocument()
    expect(calls("POST", "/saved-agents/draft")).toHaveLength(0)
    await user.click(
      screen.getByRole("button", {
        name: "Check cart health every night at 02:00",
      })
    )
    expect(screen.getByLabelText("Describe the agent")).toHaveValue(
      "Check cart health every night at 02:00"
    )
  })
})

describe("Editing the draft in place", () => {
  const patchPath = `/saved-agents/drafts/${runId}`
  const patchRoute = `PATCH ${patchPath}`

  function edited(patch: Record<string, unknown>) {
    return Response.json(draft({ number: 2, edited_by: you, ...patch }))
  }

  async function open(routes: Routes) {
    const made = app("/agents/new", {
      "POST /saved-agents/draft": answer(draft()),
      ...routes,
    })
    await describeIt(made.user, "Watch checkout")
    const panel = await draftPanel("Checkout watcher")
    return { ...made, panel }
  }

  it("edits Watches in place and shows the new draft as edited by you", async () => {
    const { user, calls, panel } = await open({
      [patchRoute]: edited({
        instructions: "Watch checkout for 5xx and latency.",
        changed: ["instructions"],
      }),
    })
    await user.click(
      within(panel).getByRole("button", { name: "Edit watches" })
    )
    const field = within(panel).getByRole("textbox", {
      name: "What to watch and when to report",
    })
    expect(field).toHaveValue("Watch checkout for 5xx errors.")
    await user.clear(field)
    await user.type(field, "Watch checkout for 5xx and latency.")
    await user.click(within(panel).getByRole("button", { name: "Done" }))

    expect(
      await within(panel).findByText("Draft 2 · edited by you · not saved")
    ).toBeInTheDocument()
    expect(
      within(panel).getByText("Watch checkout for 5xx and latency.")
    ).toBeInTheDocument()
    expect(within(panel).queryByRole("textbox")).toBeNull()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      instructions: "Watch checkout for 5xx and latency.",
    })
    expect(calls("POST", "/saved-agents")).toHaveLength(0)
  })

  it("closes an editor with Cancel, or with Done on no change, and sends nothing", async () => {
    const { user, calls, panel } = await open({ [patchRoute]: edited({}) })
    await user.click(
      within(panel).getByRole("button", { name: "Edit watches" })
    )
    await user.type(
      within(panel).getByRole("textbox", {
        name: "What to watch and when to report",
      }),
      " more"
    )
    await user.click(within(panel).getByRole("button", { name: "Cancel" }))
    expect(
      within(panel).getByText("Watch checkout for 5xx errors.")
    ).toBeInTheDocument()

    await user.click(within(panel).getByRole("button", { name: "Edit budget" }))
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(within(panel).getByText("$1.50 a run, $40.00 a month")).toBeVisible()
    expect(calls("PATCH", patchPath)).toHaveLength(0)
  })

  it("removes a read and keeps the rest", async () => {
    const { user, calls, panel } = await open({
      [patchRoute]: edited({ datasource_uids: [], changed: ["datasources"] }),
    })
    await user.click(within(panel).getByRole("button", { name: "Edit reads" }))
    await user.click(
      within(panel).getByRole("button", { name: "Remove Prometheus prod" })
    )
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(
      await within(panel).findByText("Everything you can read")
    ).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      datasource_uids: [],
      folder_ids: [],
    })
  })

  it("adds a tool from the picker", async () => {
    const { user, calls, panel } = await open({
      "GET /saved-agent-tools": {
        tools: [
          { name: "query_range", description: "Query metrics" },
          { name: "search_logs", description: "Search logs" },
        ],
      },
      [patchRoute]: edited({
        tools: ["query_range", "search_logs"],
        changed: ["tools"],
      }),
    })
    await user.click(within(panel).getByRole("button", { name: "Edit tools" }))
    await user.click(within(panel).getByRole("combobox", { name: "Tools" }))
    await user.click(await screen.findByRole("option", { name: "search_logs" }))
    await user.keyboard("{Escape}")
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(await within(panel).findByText("search_logs")).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      tools: ["query_range", "search_logs"],
    })
  })

  it("picks a team to tell", async () => {
    const { user, calls, panel } = await open({
      "GET /teams": {
        teams: [
          fixture(componentSchemas.Team, { id: teamId, name: "Checkout team" }),
        ],
        next_cursor: null,
      },
      [patchRoute]: edited({ tell_team_ids: [teamId], changed: ["tell"] }),
    })
    expect(within(panel).getByText("No one")).toBeInTheDocument()
    await user.click(within(panel).getByRole("button", { name: "Edit tell" }))
    await user.click(within(panel).getByRole("combobox", { name: "Tell" }))
    await user.click(
      await screen.findByRole("option", { name: "Checkout team" })
    )
    await user.keyboard("{Escape}")
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(await within(panel).findByText("Checkout team")).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      tell_user_ids: [],
      tell_team_ids: [teamId],
    })
  })

  it("picks a model and an effort", async () => {
    const { user, calls, panel } = await open({
      "GET /models": fixture(componentSchemas.ModelCatalogue, {
        models: [
          fixture(componentSchemas.ModelEntry, {
            id: "anthropic/sonnet",
            label: "Sonnet 5.5",
            efforts: ["low", "medium"],
          }),
        ],
        default_model: "anthropic/sonnet",
      }),
      [patchRoute]: edited({
        model: "anthropic/sonnet",
        effort: "medium",
        changed: ["model"],
      }),
    })
    expect(within(panel).getByText("Server default")).toBeInTheDocument()
    await user.click(within(panel).getByRole("button", { name: "Edit model" }))
    await user.click(within(panel).getByRole("combobox", { name: "Model" }))
    await user.click(await screen.findByRole("option", { name: "Sonnet 5.5" }))
    await user.click(within(panel).getByRole("combobox", { name: "Effort" }))
    await user.click(await screen.findByRole("option", { name: "medium" }))
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(
      await within(panel).findByText("Sonnet 5.5 · Medium")
    ).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      model: "anthropic/sonnet",
      effort: "medium",
    })
  })

  it("edits the budget and refuses a run budget above the month's", async () => {
    const { user, calls, panel } = await open({
      [patchRoute]: edited({
        cost_cap_usd: 2,
        monthly_cap_usd: 60,
        changed: ["budget"],
      }),
    })
    await user.click(within(panel).getByRole("button", { name: "Edit budget" }))
    const perRun = within(panel).getByRole("textbox", {
      name: "Budget per run",
    })
    await user.clear(perRun)
    await user.type(perRun, "90")
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(
      within(panel).getByText(
        "The budget per run cannot be more than the budget per month."
      )
    ).toBeInTheDocument()
    expect(calls("PATCH", patchPath)).toHaveLength(0)

    await user.clear(perRun)
    await user.type(perRun, "2")
    const perMonth = within(panel).getByRole("textbox", {
      name: "Budget per month",
    })
    await user.clear(perMonth)
    await user.type(perMonth, "60")
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(
      await within(panel).findByText("$2.00 a run, $60.00 a month")
    ).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      cost_cap_usd: 2,
      monthly_cap_usd: 60,
    })
  })

  it("edits a trigger and backtests the edited one", async () => {
    const changedRule = { ...rule, rule: { ...rule.rule, threshold: 3 } }
    const { user, calls, panel } = await open({
      [patchRoute]: edited({ triggers: [changedRule], changed: ["triggers"] }),
    })
    await within(panel).findByText("3 wakes in 7 days · up to $4.50")
    await user.click(
      within(panel).getByRole("button", { name: "Edit trigger" })
    )
    const threshold = within(panel).getByRole("textbox", { name: "Threshold" })
    expect(threshold).toHaveValue("2")
    await user.clear(threshold)
    await user.type(threshold, "3")
    await user.click(within(panel).getByRole("button", { name: "Done" }))

    expect(
      await within(panel).findByText(
        "Error rate of checkout above 3% for 5 minutes"
      )
    ).toBeInTheDocument()
    expect(must(calls("PATCH", patchPath)[0]).body).toEqual({
      triggers: [changedRule],
    })
    await waitFor(() => {
      expect(
        calls("POST", "/saved-agents/backtest").map((c) => c.body)
      ).toMatchObject([{ trigger: rule }, { trigger: changedRule }])
    })
  })

  it("keeps the editor open with the server's reason when an edit is refused", async () => {
    const { user, panel } = await open({
      [patchRoute]: problem(422, "tool_not_allowed", "Not allowed"),
    })
    await user.click(within(panel).getByRole("button", { name: "Edit tools" }))
    await user.click(
      within(panel).getByRole("button", { name: "Remove query_range" })
    )
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    expect(
      await within(panel).findByText(
        "The owner may not give this agent one of these tools."
      )
    ).toBeInTheDocument()
    expect(within(panel).getByRole("button", { name: "Done" })).toBeEnabled()
  })

  it("freezes the composer and every edit control while an edit is in flight", async () => {
    let release: (answer: Response) => void = () => undefined
    const held = new Promise<Response>((resolve) => {
      release = resolve
    })
    const { user, panel } = await open({ [patchRoute]: () => held })
    await user.click(
      within(panel).getByRole("button", { name: "Edit watches" })
    )
    const field = within(panel).getByRole("textbox", {
      name: "What to watch and when to report",
    })
    await user.clear(field)
    await user.type(field, "Edited.")
    await user.click(within(panel).getByRole("button", { name: "Done" }))

    await waitFor(() => {
      expect(screen.getByLabelText("Ask for a change")).toHaveAttribute(
        "readonly"
      )
    })
    expect(
      within(panel).getByRole("button", { name: "Edit budget" })
    ).toBeDisabled()
    expect(
      within(panel).getByRole("button", { name: "Edit trigger" })
    ).toBeDisabled()
    expect(
      within(panel).getByRole("button", { name: "Backtest" })
    ).toBeDisabled()

    release(edited({ instructions: "Edited.", changed: ["instructions"] }))
    await within(panel).findByText("Draft 2 · edited by you · not saved")
    expect(screen.getByLabelText("Ask for a change")).not.toHaveAttribute(
      "readonly"
    )
    expect(
      within(panel).getByRole("button", { name: "Edit budget" })
    ).toBeEnabled()
  })

  it("freezes the edit controls while Observer is drafting", async () => {
    let release: (answer: Response) => void = () => undefined
    const held = new Promise<Response>((resolve) => {
      release = resolve
    })
    const replies = [answer(draft()), held]
    const made = app("/agents/new", {
      "POST /saved-agents/draft": () => replies.shift(),
    })
    await describeIt(made.user, "Watch checkout")
    const panel = await draftPanel("Checkout watcher")
    await made.user.type(
      screen.getByLabelText("Ask for a change"),
      "Spend less"
    )
    await made.user.click(
      screen.getByRole("button", { name: "Ask for the change" })
    )
    await waitFor(() => {
      expect(
        within(panel).getByRole("button", { name: "Edit budget" })
      ).toBeDisabled()
    })
    release(answer(draft({ number: 2, changed: ["budget"] })))
    await within(panel).findByText("Draft 2 · not saved")
    expect(
      within(panel).getByRole("button", { name: "Edit budget" })
    ).toBeEnabled()
  })

  it("saves the edited draft by its run", async () => {
    const { user, calls, panel } = await open({
      [patchRoute]: edited({
        instructions: "Edited.",
        changed: ["instructions"],
      }),
      "POST /saved-agents": savedAgent,
      [`GET /saved-agents/${agentId}`]: savedAgent,
    })
    await user.click(
      within(panel).getByRole("button", { name: "Edit watches" })
    )
    const field = within(panel).getByRole("textbox", {
      name: "What to watch and when to report",
    })
    await user.clear(field)
    await user.type(field, "Edited.")
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    await within(panel).findByText("Draft 2 · edited by you · not saved")
    await user.click(within(panel).getByRole("button", { name: "Save agent" }))
    await waitFor(() => {
      expect(calls("POST", "/saved-agents")).toHaveLength(1)
    })
    expect(must(calls("POST", "/saved-agents")[0]).body).toEqual({
      draft_run_id: runId,
    })
  })
})

describe("The Manual form", () => {
  it("is gone from the new agent page", async () => {
    app("/agents/new")
    await screen.findByLabelText("Describe the agent")
    expect(screen.queryByText("Manual")).toBeNull()
    expect(screen.queryByRole("tab")).toBeNull()
    expect(screen.queryByLabelText("Name")).toBeNull()
  })
})

describe("The new agent page layout", () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  function screenWidth(width: number) {
    const real = window.matchMedia.bind(window)
    vi.spyOn(window, "matchMedia").mockImplementation((query) => {
      const max = /max-width:\s*(\d+)px/.exec(query)
      return Object.defineProperty(real(query), "matches", {
        value: max === null ? false : width <= Number(max[1]),
      })
    })
  }

  it("holds the draft panel in the page itself, beside the chat", async () => {
    app("/agents/new")
    const panel = await draftPanel("New agent")
    expect(panel.closest("main")).not.toBeNull()
    expect(
      within(panel).getByRole("separator", { name: /Resize/ })
    ).toBeInTheDocument()
  })

  it("stacks the draft card under the chat on a phone, with its rows not set before the first draft", async () => {
    screenWidth(500)
    app("/agents/new")
    const card = await screen.findByRole("region", { name: "New agent" })
    expect(within(card).getAllByText("Not set")).toHaveLength(6)
    expect(
      within(card).getByRole("button", { name: "Save agent" })
    ).toBeDisabled()
    expect(
      screen.queryByRole("complementary", { name: "New agent" })
    ).toBeNull()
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
    expect(await draftPanel("Checkout watcher")).toBeInTheDocument()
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
