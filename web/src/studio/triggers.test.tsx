import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const agentId = "0a1b2c3d-0000-4000-8000-0000000000c1"
const ruleId = "0a1b2c3d-0000-4000-8000-0000000000a1"
const eventId = "0a1b2c3d-0000-4000-8000-0000000000a2"
const scheduleId = "0a1b2c3d-0000-4000-8000-0000000000a3"
const runId = "0a1b2c3d-0000-4000-8000-0000000000d1"
const folderId = "0a1b2c3d-0000-4000-8000-0000000000f1"
const path = `/saved-agents/${agentId}`

function savedAgent(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgent, {
    id: agentId,
    name: "Checkout watcher",
    owner: { kind: "user", id: "u1", name: "Ada Lovelace" },
    instructions: "Watch checkout for errors.",
    datasource_uids: [],
    folder_ids: [],
    tools: [],
    tell: { users: [], teams: [] },
    model: null,
    effort: null,
    activation: "manual",
    cost_cap_usd: 1.5,
    monthly_cap_usd: 40,
    spent_this_month_usd: 0,
    state: "active",
    state_changed_at: "2026-12-04T10:00:00Z",
    observation_id: null,
    allowed_actions: ["update", "pause", "run", "delete"],
    runs: null,
    ...patch,
  })
}

function wake(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgentWake, {
    id: "0a1b2c3d-0000-4000-8000-0000000000b1",
    trigger_id: ruleId,
    trigger_kind: "rule",
    fired_at: "2026-12-04T10:00:00Z",
    resolved_at: null,
    outcome: "woke",
    reason: null,
    reason_text: null,
    summary: "error_rate of checkout was 6.1, above 5",
    run_id: runId,
    hop: 0,
    ...patch,
  })
}

function trigger(patch: Record<string, unknown> = {}) {
  return fixture(componentSchemas.SavedAgentTrigger, {
    id: ruleId,
    agent_id: agentId,
    kind: "rule",
    state: "active",
    cooldown_seconds: 1800,
    event: null,
    rule: {
      datasource_uid: "prom",
      signal: "error_rate",
      service: "checkout",
      comparison: "above",
      threshold: 5,
      hold_seconds: 300,
      interval_seconds: 60,
    },
    schedule: null,
    rule_status: {
      state: "firing",
      since: "2026-12-04T10:00:00Z",
      value: 6.1,
      checked_at: "2026-12-04T10:05:00Z",
    },
    next_due_at: null,
    last_woke_at: "2026-12-04T10:00:00Z",
    last_firing: wake(),
    created_at: "2026-12-01T10:00:00Z",
    updated_at: "2026-12-01T10:00:00Z",
    ...patch,
  })
}

const eventTrigger = trigger({
  id: eventId,
  kind: "event",
  state: "paused",
  rule: null,
  rule_status: null,
  event: {
    types: ["dashboard.version_created", "dashboard.moved"],
    folder_id: folderId,
  },
  last_firing: wake({
    id: "0a1b2c3d-0000-4000-8000-0000000000b2",
    trigger_id: eventId,
    trigger_kind: "event",
    outcome: "refused",
    reason: "cooldown",
    reason_text: "It woke 6 minutes ago and is quiet for 30 minutes.",
    summary: "dashboard.version_created on dashboard 9f2",
    run_id: null,
  }),
})

const scheduleTrigger = trigger({
  id: scheduleId,
  kind: "schedule",
  rule: null,
  rule_status: null,
  schedule: { interval_seconds: 600 },
  cooldown_seconds: 0,
  last_firing: null,
})

function app(routes: Routes = {}, role = asRole("editor"), tab = "setup") {
  return renderApp(`/agents/saved/${agentId}?tab=${tab}`, {
    principal: role,
    routes: {
      [`GET ${path}`]: savedAgent(),
      [`GET ${path}/triggers`]: {
        triggers: [trigger(), eventTrigger, scheduleTrigger],
      },
      [`GET ${path}/wakes`]: { wakes: [], next_cursor: null },
      "GET /folders": {
        folders: [
          fixture(componentSchemas.Folder, { id: folderId, title: "Checkout" }),
        ],
      },
      "GET /datasources": pageOf("datasources", [
        fixture(componentSchemas.DatasourceStatus, {
          uid: "prom",
          name: "Prometheus prod",
          type: "prometheus",
        }),
      ]),
      ...routes,
    },
  })
}

function backtestReply(patch: Record<string, unknown>) {
  return Response.json(
    fixture(componentSchemas.SavedAgentTriggerBacktest, {
      from: "2026-11-27T10:00:00Z",
      to: "2026-12-04T10:00:00Z",
      ...patch,
    })
  )
}

async function rowOf(sentence: string) {
  const node = await screen.findByText(sentence)
  return within(must(node.closest("li") ?? undefined))
}

async function pick(
  user: { click: (element: Element) => Promise<void> },
  row: Awaited<ReturnType<typeof rowOf>>,
  item: string
) {
  await user.click(row.getByRole("button", { name: /^More for / }))
  await user.click(await screen.findByRole("menuitem", { name: item }))
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Triggers on the saved agent page", () => {
  it("lists each trigger as a sentence with its state, rule status and last firing", async () => {
    app()
    const rule = await rowOf("Error rate of checkout above 5% for 5 minutes")
    expect(rule.getByText(/^Rule/)).toBeInTheDocument()
    expect(rule.getByText("Firing")).toBeInTheDocument()
    expect(rule.getByText(/^Woke/)).toBeInTheDocument()
    expect(rule.getByText("quiet 30 minutes after a wake")).toBeInTheDocument()
    expect(rule.getByRole("switch", { name: /^On: / })).toBeChecked()

    const event = await rowOf("Version saved, Dashboard moved in Checkout")
    expect(event.getByText("Paused")).toBeInTheDocument()
    expect(event.getByRole("switch", { name: /^On: / })).not.toBeChecked()

    const schedule = await rowOf("Every 10 minutes")
    expect(schedule.getByText("Not fired yet")).toBeInTheDocument()
    expect(
      schedule.getByText("wakes every time it matches")
    ).toBeInTheDocument()
  })

  it("shows why a wake was refused, in the server's words", async () => {
    app()
    const event = await rowOf("Version saved, Dashboard moved in Checkout")
    expect(event.getByText(/^Not woken/)).toBeInTheDocument()
    expect(
      event.getByText("It woke 6 minutes ago and is quiet for 30 minutes.")
    ).toBeInTheDocument()
  })

  it("pauses and resumes a trigger", async () => {
    const { user, calls } = app({
      [`PATCH ${path}/triggers/${ruleId}`]: trigger({ state: "paused" }),
      [`PATCH ${path}/triggers/${eventId}`]: eventTrigger,
    })
    const rule = await rowOf("Error rate of checkout above 5% for 5 minutes")
    await user.click(rule.getByRole("switch", { name: /^On: / }))
    await waitFor(() => {
      expect(calls("PATCH", `${path}/triggers/${ruleId}`)).toHaveLength(1)
    })
    expect(must(calls("PATCH", `${path}/triggers/${ruleId}`)[0]).body).toEqual({
      state: "paused",
    })
    const event = await rowOf("Version saved, Dashboard moved in Checkout")
    await user.click(event.getByRole("switch", { name: /^On: / }))
    await waitFor(() => {
      expect(calls("PATCH", `${path}/triggers/${eventId}`)).toHaveLength(1)
    })
    expect(must(calls("PATCH", `${path}/triggers/${eventId}`)[0]).body).toEqual(
      {
        state: "active",
      }
    )
  })

  it("deletes a trigger after a confirmation", async () => {
    const { user, calls } = app({
      [`DELETE ${path}/triggers/${scheduleId}`]: null,
    })
    const schedule = await rowOf("Every 10 minutes")
    await pick(user, schedule, "Delete trigger")
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete trigger" })
    )
    await waitFor(() => {
      expect(calls("DELETE", `${path}/triggers/${scheduleId}`)).toHaveLength(1)
    })
  })

  it("adds a schedule after replaying it over the last 7 days", async () => {
    const { user, calls } = app({
      [`POST ${path}/triggers/backtest`]: backtestReply({
        kind: "schedule",
        from: "2026-11-27T10:00:00Z",
        to: "2026-12-04T10:00:00Z",
        matching: 1008,
        would_wake: 336,
        truncated: false,
        no_data: false,
        series: [],
        threshold: null,
        estimated_spend_usd: 67.2,
        upper_bound_spend_usd: 504,
      }),
      [`POST ${path}/triggers`]: scheduleTrigger,
    })
    await user.click(await screen.findByRole("button", { name: "Add trigger" }))
    await user.click(screen.getByRole("combobox", { name: "Kind" }))
    await user.click(await screen.findByRole("option", { name: "Schedule" }))
    const every = screen.getByLabelText("Every")
    await user.clear(every)
    await user.type(every, "10")
    await user.click(screen.getByRole("button", { name: "Backtest" }))
    expect(
      await screen.findByText(
        "Would have woken the agent 336 times in the last 7 days."
      )
    ).toBeInTheDocument()
    expect(
      screen.getByText(/About \$67\.20 at the cost of its recent runs/)
    ).toBeInTheDocument()
    expect(screen.getByText(/At most \$504\.00/)).toBeInTheDocument()
    expect(must(calls("POST", `${path}/triggers/backtest`)[0]).body).toEqual({
      kind: "schedule",
      schedule: { interval_seconds: 600 },
    })
    const form = screen.getByRole("form", { name: "Add a trigger" })
    await user.click(within(form).getByRole("button", { name: "Add trigger" }))
    await waitFor(() => {
      expect(calls("POST", `${path}/triggers`)).toHaveLength(1)
    })
    expect(must(calls("POST", `${path}/triggers`)[0]).body).toEqual({
      kind: "schedule",
      schedule: { interval_seconds: 600 },
    })
  })

  it("backtests a rule with its series and threshold line", async () => {
    const { user, calls } = app({
      [`POST ${path}/triggers/backtest`]: backtestReply({
        kind: "rule",
        matching: 2,
        would_wake: 1,
        series: [
          { at: "2026-12-04T09:50:00Z", value: 1 },
          { at: "2026-12-04T09:55:00Z", value: 6 },
          { at: "2026-12-04T10:00:00Z", value: 2 },
        ],
        threshold: 5,
        estimated_spend_usd: null,
        upper_bound_spend_usd: 1.5,
      }),
    })
    const rule = await rowOf("Error rate of checkout above 5% for 5 minutes")
    await pick(user, rule, "Edit trigger")
    await user.click(screen.getByRole("button", { name: "Backtest" }))
    expect(
      await screen.findByText(
        "Would have woken the agent 1 time in the last 7 days."
      )
    ).toBeInTheDocument()
    expect(
      screen.getByText("It matched 2 times; the quiet time held the rest back.")
    ).toBeInTheDocument()
    expect(
      screen.getByText(/No priced run yet to estimate from/)
    ).toBeInTheDocument()
    expect(
      screen.getByRole("img", {
        name: "The signal over the last 7 days, with the threshold line",
      })
    ).toBeInTheDocument()
    expect(
      must(calls("POST", `${path}/triggers/backtest`)[0]).body
    ).toMatchObject({
      kind: "rule",
      rule: { service: "checkout", threshold: 5, hold_seconds: 300 },
    })
  })

  it("saves a changed rule through a PATCH of its filter", async () => {
    const { user, calls } = app({
      [`PATCH ${path}/triggers/${ruleId}`]: trigger(),
    })
    const rule = await rowOf("Error rate of checkout above 5% for 5 minutes")
    await pick(user, rule, "Edit trigger")
    const service = screen.getByLabelText("Service")
    await user.clear(service)
    await user.type(service, "cart")
    await user.click(screen.getByRole("button", { name: "Save trigger" }))
    await waitFor(() => {
      expect(calls("PATCH", `${path}/triggers/${ruleId}`)).toHaveLength(1)
    })
    expect(
      must(calls("PATCH", `${path}/triggers/${ruleId}`)[0]).body
    ).toMatchObject({
      rule: { service: "cart", hold_seconds: 300 },
      cooldown_seconds: 1800,
    })
  })

  it("shows a prompt in the datasource select and units beside the minutes", async () => {
    const { user } = app()
    await user.click(await screen.findByRole("button", { name: "Add trigger" }))
    await user.click(screen.getByRole("combobox", { name: "Kind" }))
    await user.click(await screen.findByRole("option", { name: "Rule" }))
    const datasource = screen.getByRole("combobox", { name: "Datasource" })
    expect(datasource).toHaveTextContent("Choose a datasource")
    const hold = screen.getByLabelText("For")
    expect(hold.parentElement).toHaveTextContent("minutes")
    expect(screen.getByLabelText("Quiet time after a wake")).toBeInTheDocument()
  })

  it("asks for what a trigger needs before sending it", async () => {
    const { user, calls } = app()
    await user.click(await screen.findByRole("button", { name: "Add trigger" }))
    const form = screen.getByRole("form", { name: "Add a trigger" })
    await user.click(within(form).getByRole("button", { name: "Add trigger" }))
    expect(
      await screen.findByText("Pick at least one event type.")
    ).toBeInTheDocument()
    expect(calls("POST", `${path}/triggers`)).toHaveLength(0)
  })

  it("shows the server's reason when a trigger is refused", async () => {
    const { user } = app({
      [`POST ${path}/triggers`]: problem(422, "trigger_limit", "Too many"),
    })
    await user.click(await screen.findByRole("button", { name: "Add trigger" }))
    await user.click(screen.getByRole("combobox", { name: "Kind" }))
    await user.click(await screen.findByRole("option", { name: "Schedule" }))
    const form = screen.getByRole("form", { name: "Add a trigger" })
    await user.click(within(form).getByRole("button", { name: "Add trigger" }))
    expect(
      await screen.findByText(/has as many triggers as it may have/)
    ).toBeInTheDocument()
  })

  it("offers a Viewer no way to change a trigger", async () => {
    app(
      { [`GET ${path}`]: savedAgent({ allowed_actions: [] }) },
      asRole("viewer")
    )
    await screen.findByText("Every 10 minutes")
    expect(screen.queryByRole("button", { name: "Add trigger" })).toBeNull()
    expect(screen.queryByRole("switch", { name: /^On: / })).toBeNull()
    expect(screen.queryByRole("button", { name: /^More for / })).toBeNull()
  })

  it("says so when nothing wakes the agent, and adds the first trigger", async () => {
    const { user } = app({ [`GET ${path}/triggers`]: { triggers: [] } })
    expect(await screen.findByText(/Nothing wakes it yet/)).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Add trigger" }))
    expect(
      screen.getByRole("form", { name: "Add a trigger" })
    ).toBeInTheDocument()
    expect(screen.queryByText(/Nothing wakes it yet/)).toBeNull()
  })

  it("names each trigger's controls by its sentence and returns focus to its menu", async () => {
    const { user } = app()
    const schedule = await rowOf("Every 10 minutes")
    expect(
      schedule.getByRole("switch", { name: "On: Every 10 minutes" })
    ).toBeInTheDocument()
    await pick(user, schedule, "Delete trigger")
    const dialog = await screen.findByRole("alertdialog")
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() => {
      expect(
        schedule.getByRole("button", { name: "More for Every 10 minutes" })
      ).toHaveFocus()
    })
  })
})

describe("Wake history", () => {
  it("lists woken and refused wakes and pages through them", async () => {
    const second = wake({
      id: "0a1b2c3d-0000-4000-8000-0000000000b9",
      outcome: "refused",
      reason: "paused_budget",
      reason_text: "The agent has used its monthly budget.",
      summary: "scheduled every 10 minutes",
      run_id: null,
      trigger_kind: "schedule",
      fired_at: "2026-12-03T10:00:00Z",
    })
    const { user, calls } = app(
      {
        [`GET ${path}/wakes`]: (call: { search: URLSearchParams }) =>
          call.search.get("cursor") === "c2"
            ? { wakes: [second], next_cursor: null }
            : {
                wakes: [wake({ resolved_at: "2026-12-04T10:30:00Z" })],
                next_cursor: "c2",
              },
      },
      asRole("editor"),
      "runs"
    )
    const heading = await screen.findByRole("heading", { name: "Wake history" })
    const section = within(must(heading.closest("section") ?? undefined))
    expect(
      await section.findByText("error_rate of checkout was 6.1, above 5")
    ).toBeInTheDocument()
    expect(section.getByText(/Back to normal/)).toBeInTheDocument()
    expect(section.getByRole("link", { name: "Open run" })).toHaveAttribute(
      "href",
      `/c/${runId}`
    )
    await user.click(section.getByRole("button", { name: "Show more" }))
    expect(
      await section.findByText("The agent has used its monthly budget.")
    ).toBeInTheDocument()
    expect(section.getByText("Not woken")).toBeInTheDocument()
    expect(section.queryByRole("button", { name: "Show more" })).toBeNull()
    expect(
      calls("GET", `${path}/wakes`).map((call) => call.search.get("cursor"))
    ).toEqual([null, "c2"])
  })

  it("says when nothing has woken the agent yet", async () => {
    app({}, asRole("editor"), "runs")
    expect(
      await screen.findByText("No trigger has woken or been refused yet.")
    ).toBeInTheDocument()
  })
})
