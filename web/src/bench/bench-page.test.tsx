import { screen, waitFor, within } from "@testing-library/react"
import { toast } from "sonner"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { components } from "@/api/schema.gen"
import { componentSchemas } from "@/api/schema.zod.gen"
import type { Answer } from "@/answers/queries"
import type { ObserveRequest } from "@/observe/queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import {
  appAdmin,
  appEditor,
  renderApp,
  type AppRoutes,
} from "@/test/app-router"
import { useRailStore } from "@/bench/rail-store"
import { frame, num, t0 } from "@/test/panel-frames"
import { must } from "@/panels/must"
import { panelData, preparePanelEnvironment } from "@/test/panel-render"
import { pageOf } from "@/test/paged"

const at = (minute: number) => new Date(t0 + minute * 60_000).toISOString()

const prom = fixture(componentSchemas.DatasourceStatus, {
  uid: "prom",
  type: "prometheus",
  name: "Prom",
  source: "file",
  healthy: true,
  health_state: "healthy",
  audience: "everyone",
})

function finding(patch: Partially<Answer> = {}): Answer {
  return fixture(componentSchemas.Finding, {
    id: "f1",
    agent_request_id: "r1",
    observation_id: null,
    dashboard_id: null,
    ask_on: null,
    title: "Checkout slowed after the deploy",
    markdown: "Checkout slowed after the api v2 deploy.\n\nMore detail.",
    from: at(0),
    to: at(60),
    suggested_change: null,
    restricted: false,
    evidence: [
      {
        id: "evidence-1",
        type: "timeseries",
        title: "p95 latency",
        datasource: "prom",
        gridPos: { x: 0, y: 0, w: 12, h: 8 },
        queries: [{ query: "histogram_quantile(0.95, rate(x[5m]))" }],
      },
      {
        id: "evidence-2",
        type: "stat",
        title: "Error rate",
        datasource: "prom",
        gridPos: { x: 12, y: 0, w: 12, h: 8 },
        queries: [{ query: "sum(rate(errors[5m]))" }],
      },
    ],
    claims: [
      {
        text: "p95 rose to 840 ms at 10:05",
        figures: [{ text: "840 ms", value: 840, unit: "ms", quantity: "p95" }],
        evidence: ["evidence-1"],
        inferred: false,
      },
      {
        text: "Errors stayed flat",
        figures: [],
        evidence: ["evidence-2"],
        inferred: true,
      },
    ],
    checked_datasources: [{ uid: "prom", name: "Prom" }],
    not_checked: [
      { name: "Loki", datasource: null, reason: "timed_out", note: null },
    ],
    root_cause: {
      component: "api",
      kind: "deploy",
      summary: "The api v2 deploy",
    },
    causes: [
      fixture(componentSchemas.FindingCause, {
        stated: true,
        relation: "independent",
        mechanism: "A slower serializer",
        onset: at(5),
        trigger: { kind: "deploy", key: "api", value: "v2" },
        evidence: {
          panels: ["evidence-1"],
          facts: [],
          trace_ids: [],
          queries: [],
        },
      }),
    ],
    hypotheses: [
      {
        text: "The deploy",
        status: "confirmed",
        evidence: ["evidence-1"],
        detail: "Latency moved at the rollout",
      },
      {
        text: "Database load",
        status: "ruled_out",
        evidence: ["evidence-2"],
        detail: null,
      },
    ],
    onset: at(5),
    strength: 2,
    ...patch,
  })
}

function run(patch: Partially<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    kind: "investigate",
    title: "Checkout",
    prompt: "Why is checkout slow?",
    intent: "ask",
    investigation: true,
    dashboard_id: null,
    chat_id: "c1",
    status: "succeeded",
    state: "succeeded",
    result_kind: "answer",
    allowed_actions: ["rerun"],
    build: null,
    live_text: null,
    error: null,
    failure_code: null,
    proposal_id: null,
    queue_position: null,
    can_cancel: false,
    read_only: false,
    redacted: false,
    shared_thread_id: null,
    subject_observation_id: null,
    requested_by: { kind: "user", id: appEditor.id, name: appEditor.name },
    created_at: at(60),
    started_at: at(60),
    finished_at: at(61),
    from: at(0),
    to: at(60),
    as_of: null,
    scope: null,
    versions: [],
    steps: [
      fixture(componentSchemas.AgentStep, {
        phase: "query",
        tool: "query_range",
        status: "ok",
        message: "",
        duration_ms: 1200,
        query: {
          datasource_uid: "prom",
          datasource_name: "Prom",
          text: "histogram_quantile(0.95, rate(x[5m]))",
          rows: 0,
          series: 1,
          points: 60,
          empty: false,
          evidence_id: "evidence-1",
        },
      }),
      fixture(componentSchemas.AgentStep, {
        phase: "query",
        tool: "query_range",
        status: "error",
        code: "query_timeout",
        message: "timeout",
        duration_ms: 30_000,
      }),
    ],
    usage: fixture(componentSchemas.AgentUsage, {
      cost_usd: 0.12,
      calls_used: 4,
      call_limit: 20,
      stage: "conclude",
      hypotheses: [
        {
          id: "h1",
          text: "The deploy",
          status: "supported",
          evidence: ["latency moved"],
        },
        { id: "h2", text: "Database load", status: "ruled_out" },
      ],
    }),
    finding: finding(),
    ...patch,
  })
}

function chat(
  turns: ObserveRequest[],
  scope: Partially<components["schemas"]["Scope"]> | null = null
) {
  return fixture(componentSchemas.ChatDetail, {
    chat: fixture(componentSchemas.Chat, {
      id: "c1",
      title: "Checkout",
      dashboard_id: null,
      dashboard_title: null,
      observation_id: null,
      read_only: false,
      scope: scope === null ? null : fixture(componentSchemas.Scope, scope),
      queued_turn: null,
      last_turn: null,
      pinned_at: null,
    }),
    turns,
  })
}

const series = panelData([
  frame([
    { name: "Time", type: "time", values: [t0, t0 + 300_000, t0 + 600_000] },
    num("Value", [200, 840, 820]),
  ]),
])

function open(
  turns = [run()],
  routes: AppRoutes = {},
  scope: Partially<components["schemas"]["Scope"]> | null = null
) {
  return renderApp("/c/r1", {
    principal: appEditor,
    routes: {
      "GET /agent": fixture(componentSchemas.AgentInfo, {
        available: true,
        model: "m1",
        effort: null,
      }),
      "GET /datasources": pageOf("datasources", [prom]),
      "GET /chats/c1": chat(turns, scope),
      "GET /chats/c1/pins": { pins: [] },
      ...Object.fromEntries(
        turns.map((turn) => [`GET /observe/${turn.id}`, { request: turn }])
      ),
      "GET /observe/f1/answer/panels/evidence-1/data": series,
      "GET /observe/f1/answer/panels/evidence-2/data": panelData([
        frame([num("Value", [0.2])]),
      ]),
      ...routes,
    },
  })
}

preparePanelEnvironment(1600, 900)

const railInitial = useRailStore.getState()

afterEach(() => useRailStore.setState(railInitial, true))

describe("an investigation's answer", () => {
  it("shows the cause, its strength, what was ruled out and what was not read", async () => {
    open()
    const request = await screen.findByRole("region", { name: "Request r1" })
    expect(
      await within(request).findByRole("img", {
        name: /^p95 latency: 1 series/,
      })
    ).toBeInTheDocument()
    const finding = screen.getByLabelText("Saved answer")
    expect(finding).toHaveTextContent(
      "CauseThe api v2 deploy A slower serializer"
    )
    expect(finding).toHaveTextContent(
      "StrengthConfirmed by 2 readsLatency moved at the rollout"
    )
    expect(finding).toHaveTextContent("Ruled outDatabase load")
    expect(finding).toHaveTextContent("Not checkedLoki (timed out)")
    expect(within(request).getByText("Partial answer")).toBeInTheDocument()
    expect(
      within(request).getByRole("list", { name: "Investigation stages" })
    ).toHaveTextContent("Orient, doneHypothesize, doneTest, doneConclude, done")
    expect(
      await within(request).findByRole("button", {
        name: /^Annotation: deploy api v2 at 21 Nov 10:05/,
      })
    ).toBeInTheDocument()
    expect(
      within(request).getByText(
        "The observation starts with the cause, E1 and the ledger."
      )
    ).toBeInTheDocument()
  })

  it("keeps the ledger beside the chat and opens evidence in the rail", async () => {
    vi.stubGlobal("innerWidth", 2400)
    const app = open()
    const rail = await screen.findByRole("complementary", { name: "Evidence" })
    expect(
      within(rail).getByRole("list", { name: "Hypothesis ledger" })
    ).toHaveTextContent("H1ConfirmedThe deploylatency moved")
    await app.user.click(
      within(screen.getByLabelText("Saved answer")).getByRole("button", {
        name: "Evidence E2: Error rate",
      })
    )
    await waitFor(() =>
      expect(
        within(rail).getByRole("tab", { name: "Evidence 2" })
      ).toHaveAttribute("aria-selected", "true")
    )
  })

  it("opens the evidence in a sheet from the top row when the rail cannot dock", async () => {
    vi.stubGlobal("innerWidth", 1100)
    const app = open()
    await screen.findByRole("region", { name: "Request r1" })
    expect(
      screen.queryByRole("complementary", { name: "Evidence" })
    ).not.toBeInTheDocument()
    await app.user.click(
      await screen.findByRole("button", { name: "Evidence" })
    )
    expect(
      await screen.findByRole("tab", { name: /^Ledger/ })
    ).toBeInTheDocument()
  })

  it("writes each figure's window in the zone the scope bar shows", async () => {
    open([run()], {}, { time_zone: "Asia/Kolkata" })
    const request = await screen.findByRole("region", { name: "Request r1" })
    expect(
      (await within(request).findAllByText(/21 Nov 15:30 to 16:30/)).length
    ).toBeGreaterThan(0)
  })

  it("re-runs the question over another window", async () => {
    const app = open([run()], {
      "POST /observe/r1/rerun": {
        request: run({
          id: "r2",
          status: "queued",
          state: "queued",
          finding: null,
        }),
      },
    })
    await app.user.click(await screen.findByRole("button", { name: "Re-run" }))
    const form = screen.getByRole("form", { name: "Re-run the same question" })
    await app.user.click(within(form).getByRole("button", { name: "Last 6h" }))
    await app.user.click(within(form).getByRole("button", { name: "Re-run" }))
    await waitFor(() =>
      expect(app.sent("POST", "/observe/r1/rerun")).toHaveLength(1)
    )
  })

  it("shares the answer into an observation it may go to", async () => {
    const target = (id: string, title: string, refused: boolean) => ({
      observation_id: id,
      title,
      state: "open" as const,
      folder_id: "f",
      folder_title: "Team",
      updated_at: at(0),
      refused,
    })
    const preview = fixture(componentSchemas.SharePreview, {
      run_id: "r1",
      from: at(0),
      to: at(60),
      as_of: null,
      target: {
        kind: "observation",
        id: "o1",
        thread_id: null,
        new_thread: true,
        on_the_page: false,
      },
      shared: {
        title: "Checkout",
        lead: "Checkout slowed",
        claims: finding().claims ?? [],
        evidence: [
          {
            id: "evidence-1",
            title: "p95 latency",
            datasources: ["prom"],
            from: at(0),
            to: at(60),
          },
        ],
        checked: ["prom"],
        checked_datasources: [{ uid: "prom", name: "Prom" }],
        not_checked: [],
      },
      not_shared: ["steps", "ledger"],
      restricted: null,
    })
    const app = open([run()], {
      "GET /observe/r1/share-targets": {
        targets: [
          target("o1", "Checkout incident", false),
          target("o2", "Admin review", true),
        ],
        next_cursor: null,
        restricted: {
          code: "restricted_answer",
          run_read: false,
          datasources: [],
          evidence: [],
        },
      },
      "GET /observe/r1/share-preview": preview,
      "POST /observe/r1/share": {
        thread_id: "t1",
        message_id: "m1",
        replayed: false,
      },
    })
    await app.user.click(
      await screen.findByRole("button", { name: "Share into a thread" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Share this answer",
    })
    expect(
      await within(panel).findByText(/the others are unavailable\.$/)
    ).toBeInTheDocument()
    await app.user.click(within(panel).getByRole("combobox"))
    expect(
      await screen.findByRole("option", {
        name: "Observation: Admin review (cannot take this answer)",
      })
    ).toHaveAttribute("aria-disabled", "true")
    await app.user.click(
      screen.getByRole("option", { name: "Observation: Checkout incident" })
    )
    expect(
      await within(panel).findByText("2 claims · evidence E1 · Checked Prom")
    ).toBeInTheDocument()
    expect(within(panel).getByText("The hypothesis ledger")).toBeInTheDocument()
    await app.user.type(
      within(panel).getByLabelText("Note (optional)"),
      "  for the  review "
    )
    await app.user.click(
      within(panel).getByRole("button", { name: "Share answer" })
    )
    await waitFor(() =>
      expect(app.sent("POST", "/observe/r1/share")[0]?.body).toEqual({
        observation_id: "o1",
        note: "for the review",
      })
    )
  })

  it("lines up the claims of two runs of the question and shows the older answer", async () => {
    const versions = [
      fixture(componentSchemas.RunVersion, {
        id: "r0",
        state: "succeeded",
        from: at(-120),
        to: at(-60),
        as_of: null,
        created_at: at(-60),
      }),
      fixture(componentSchemas.RunVersion, {
        id: "r1",
        state: "succeeded",
        from: at(0),
        to: at(60),
        as_of: null,
        created_at: at(60),
      }),
    ]
    const older = run({
      id: "r0",
      from: at(-120),
      to: at(-60),
      versions,
      finding: finding({
        id: "f0",
        agent_request_id: "r0",
        claims: [
          {
            text: "p95 rose to 420 ms at 08:05",
            figures: [
              { text: "420 ms", value: 420, unit: "ms", quantity: "p95" },
            ],
            evidence: ["evidence-1"],
            inferred: false,
          },
        ],
      }),
    })
    const app = open([run({ versions })], {
      "GET /observe/r0": { request: older },
      "GET /observe/f0/answer/panels/evidence-1/data": series,
      "GET /observe/f0/answer/panels/evidence-2/data": panelData([
        frame([num("Value", [0.1])]),
      ]),
    })
    const tabs = await screen.findByRole("tablist", { name: "Versions" })
    await app.user.click(within(tabs).getByRole("tab", { name: "Compare" }))
    const strip = screen.getByRole("region", {
      name: "Versions of this question",
    })
    expect(strip).toHaveTextContent("2 runs of this question")
    const table = await within(strip).findByRole("table", {
      name: "Claims compared",
    })
    expect(within(table).getAllByRole("row")[1]).toHaveTextContent(
      "Numbers moved: p95 rose to 840 ms at 10:051p95 rose to 420 ms at 08:051"
    )
    expect(within(table).getAllByRole("row")[2]).toHaveTextContent(
      "Errors stayed flat2No matching claim"
    )
    expect(
      within(strip).getByText("1 claim's numbers moved.")
    ).toBeInTheDocument()
    await app.user.click(must(within(tabs).getAllByRole("tab")[1]))
    expect(
      await within(strip).findByText(/^The answer of the run that read/)
    ).toBeInTheDocument()
    expect(strip).toHaveTextContent("p95 rose to 420 ms at 08:05")
  })

  it("narrows a step that timed out to a shorter window", async () => {
    const app = open([run()], {
      "POST /observe/r1/rerun": {
        request: run({
          id: "r2",
          status: "queued",
          state: "queued",
          finding: null,
        }),
      },
    })
    await app.user.click(
      await screen.findByRole("button", { name: "Narrow to 15m" })
    )
    await waitFor(() =>
      expect(app.sent("POST", "/observe/r1/rerun")[0]?.body).toEqual({
        from: String(t0 + 45 * 60_000),
        to: String(t0 + 60 * 60_000),
        time_zone: "UTC",
      })
    )
  })
})

const move = fixture(componentSchemas.SignalMove, {
  service: "checkout",
  measure: "errors_per_minute",
  label: "errors per minute",
  datasource: "prom",
  previous: 2,
  current: 9,
  factor: 4.5,
  direction: "up",
  change: "up 4.5x",
  since: at(30),
  points: [
    { at: at(0), value: 2 },
    { at: at(60), value: 9 },
  ],
})

function openStart(principal = appEditor, routes: AppRoutes = {}) {
  return renderApp("/ask", {
    principal,
    routes: {
      "GET /agent": fixture(componentSchemas.AgentInfo, {
        available: true,
        model: "m1",
        effort: null,
      }),
      "GET /datasources": pageOf("datasources", [
        prom,
        fixture(componentSchemas.DatasourceStatus, {
          uid: "loki",
          type: "loki",
          name: "Loki",
          source: "file",
          healthy: false,
          health_state: "failing",
          failure_kind: "transient",
          audience: "everyone",
        }),
      ]),
      "GET /chats": { chats: [], next_cursor: null },
      "GET /signals/services": fixture(componentSchemas.SignalServices, {
        window_seconds: 3600,
        services: [
          {
            name: "checkout",
            signals: ["metrics"],
            sources: [{ datasource: "prom", signal: "metrics" }],
          },
          { name: "cart", signals: ["logs"], sources: [] },
        ],
        truncated: false,
        read: [],
        unavailable: [],
      }),
      "GET /signals/changed": fixture(componentSchemas.SignalChanges, {
        window_seconds: 3600,
        refresh_seconds: 60,
        moves: [move],
        read: [
          {
            datasource: "prom",
            type: "prometheus",
            source: "x",
            from: at(0),
            to: at(60),
            read_at: at(60),
            services: 1,
            truncated: false,
          },
        ],
        unavailable: [],
      }),
      "GET /signals/suggestions": fixture(componentSchemas.SuggestedQuestions, {
        window_seconds: 3600,
        suggestions: [
          {
            kind: "investigate",
            text: "Why are checkout errors up?",
            basis: "changed",
            service: "checkout",
          },
          {
            kind: "ask",
            text: "Which services are busiest?",
            basis: "services",
          },
        ],
      }),
      ...routes,
    },
  })
}

function signalReads(app: ReturnType<typeof open>, path: string): string[] {
  return app.sent("GET", path).map((request) => request.search.toString())
}

describe("the start page", () => {
  it("lists what changed in scope and starts a question from a move", async () => {
    vi.stubGlobal("innerWidth", 2400)
    const started = run({
      id: "r9",
      status: "queued",
      state: "queued",
      finding: null,
    })
    const app = openStart(appEditor, {
      "POST /observe": { request: started },
      "GET /observe/r9": { request: started },
      "GET /chats/c1": chat([started]),
      "GET /chats/c1/pins": { pins: [] },
    })
    const rail = await screen.findByRole("complementary", {
      name: "What is happening in this scope",
    })
    expect(
      await within(rail).findByText(
        "The biggest moves in the last 1h, against the hour before. Read from Prom every minute."
      )
    ).toBeInTheDocument()
    expect(
      within(rail).getByRole("list", { name: "What changed" })
    ).toHaveTextContent("checkout errors per minuteup 4.5x")
    await app.user.click(
      within(rail).getByRole("tab", { name: /^Datasources/ })
    )
    expect(
      within(rail).getByRole("list", { name: "Datasources" })
    ).toHaveTextContent(/Loki.*unreachable/)
    await app.user.click(
      within(rail).getByRole("button", { name: "Close the rail" })
    )
    expect(
      screen.queryByRole("complementary", {
        name: "What is happening in this scope",
      })
    ).not.toBeInTheDocument()
    await app.user.click(screen.getByRole("button", { name: "What changed" }))
    const reopened = await screen.findByRole("complementary", {
      name: "What is happening in this scope",
    })
    await app.user.click(
      within(reopened).getByRole("tab", { name: /^Changed/ })
    )
    await app.user.click(
      within(reopened).getByRole("button", {
        name: "Investigate: Why is checkout errors per minute up 4.5x since 10:30?",
      })
    )
    await waitFor(() =>
      expect(app.sent("POST", "/observe")[0]?.body).toMatchObject({
        prompt: "Why is checkout errors per minute up 4.5x since 10:30?",
        kind: "investigate",
      })
    )
  })

  it("sends a suggested question over the scope's window", async () => {
    const started = run({
      id: "r9",
      status: "queued",
      state: "queued",
      finding: null,
    })
    const app = openStart(appEditor, {
      "POST /observe": { request: started },
      "GET /observe/r9": { request: started },
      "GET /chats/c1": chat([started]),
      "GET /chats/c1/pins": { pins: [] },
    })
    const suggested = await screen.findByRole("group", {
      name: "Suggested questions",
    })
    await app.user.click(
      within(suggested).getByRole("button", {
        name: /Investigate.*Why are checkout errors up\?/,
      })
    )
    await waitFor(() =>
      expect(app.sent("POST", "/observe")[0]?.body).toMatchObject({
        prompt: "Why are checkout errors up?",
        from: "now-1h",
        to: "now",
      })
    )
    await waitFor(() =>
      expect(app.router.state.location.pathname).toBe("/c/r9")
    )
  })

  it("re-reads the signals for the services chosen in scope", async () => {
    const app = openStart()
    await screen.findByRole("group", { name: "Suggested questions" })
    await app.user.click(
      screen.getByRole("button", { name: "Choose services, All services" })
    )
    const popover = await screen.findByRole("dialog")
    await app.user.click(
      await within(popover).findByRole("checkbox", { name: "checkout" })
    )
    await waitFor(() =>
      expect(signalReads(app, "/signals/suggestions").at(-1)).toContain(
        "service=checkout"
      )
    )
    expect(
      screen.getByRole("button", { name: "Choose services, checkout" })
    ).toBeInTheDocument()
    await app.user.click(
      screen.getByRole("button", { name: "Choose datasources, 1 of 2 healthy" })
    )
    expect(
      await screen.findByRole("list", { name: "Datasources" })
    ).toHaveTextContent(/Loki/)
  })

  it("lets an Admin replay a past moment", async () => {
    const app = openStart(appAdmin)
    await screen.findByRole("group", { name: "Suggested questions" })
    await app.user.click(
      screen.getByRole("button", { name: /^Window: Last 1h/ })
    )
    const popover = await screen.findByRole("dialog")
    const field = within(popover).getByLabelText("Replay as of a time in UTC")
    await app.user.type(field, "2999-01-01 00:00")
    await app.user.click(
      within(popover).getByRole("button", { name: "Replay" })
    )
    expect(within(popover).getByRole("alert")).toHaveTextContent(
      "Pick a time in the past."
    )
    await app.user.clear(field)
    await app.user.type(field, "2026-11-14 09:00")
    await app.user.click(
      within(popover).getByRole("button", { name: "Replay" })
    )
    expect(
      await screen.findByRole("button", {
        name: /^Replaying as of 14 Nov 09:00/,
      })
    ).toBeInTheDocument()
    await waitFor(() =>
      expect(signalReads(app, "/signals/suggestions").at(-1)).toContain(
        `as_of=${Date.parse("2026-11-14T09:00:00Z")}`
      )
    )
  })
})

type Proposal = ReturnType<typeof componentSchemas.Proposal.parse>

const lin = { kind: "user" as const, id: "lin", name: "Lin" }

function proposal(patch: Partially<Proposal> = {}): Proposal {
  return fixture(componentSchemas.Proposal, {
    id: "p1",
    dashboard_id: "d1",
    state: "open",
    title: "Add error panel",
    revision: 2,
    author: { kind: "user", id: appEditor.id, name: appEditor.name },
    awaits: "requester",
    waiting_for: null,
    allowed_actions: ["merge", "discard", "update"],
    closed_by: null,
    merged_version: null,
    base_version: 3,
    latest_version: 3,
    target_version: 4,
    mergeability: "current",
    spec: {
      title: "API",
      panels: [
        { id: "a", title: "Errors", type: "timeseries" },
        { id: "b", title: "Latency", type: "timeseries" },
      ],
    },
    panel_counts: { added: 1, changed: 1, removed: 0, moved: 0 },
    panel_changes: [
      {
        id: "a",
        title: "Errors",
        type: "timeseries",
        change: "added",
        fields: [],
        comments: null,
      },
      {
        id: "b",
        title: "Latency",
        type: "timeseries",
        change: "changed",
        fields: ["unit"],
        comments: null,
      },
    ],
    diff: [{ op: "replace", path: "/panels/b/unit", from: "s", to: "ms" }],
    query_check: { checked_panels: 1, panels_with_data: 1 },
    run_id: "r1",
    ...patch,
  })
}

const revise = run({
  kind: "build",
  investigation: false,
  intent: "apply",
  dashboard_id: "d1",
  result_kind: "proposal",
  proposal_id: "p1",
  finding: null,
  steps: [],
  usage: null,
  base_version: 3,
  comment_id: null,
})

function openProposal(shown: Proposal, routes: AppRoutes = {}) {
  return open([revise], {
    "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
      chat: fixture(componentSchemas.Chat, {
        id: "c1",
        title: "API",
        dashboard_id: "d1",
        dashboard_title: "API",
        observation_id: null,
        read_only: false,
        scope: null,
        queued_turn: null,
        last_turn: null,
        pinned_at: null,
      }),
      turns: [revise],
    }),
    "GET /proposals/p1": shown,
    "GET /dashboards/d1": dashboard,
    "GET /dashboards/d1/versions/3": dashboard,
    ...routes,
  })
}

const dashboard = fixture(componentSchemas.DashboardWithVersion, {
  dashboard: {
    id: "d1",
    title: "API",
    permissions: { comment: true, edit: true, manage: false, create: false },
  },
})

function summary(
  patch: Partially<ReturnType<typeof componentSchemas.ProposalSummary.parse>>
) {
  return fixture(componentSchemas.ProposalSummary, {
    id: "p1",
    dashboard_id: "d1",
    ...patch,
  })
}

describe("a revise run's proposal", () => {
  afterEach(() => toast.dismiss())

  it("previews the changed panels and applies them as the next version", async () => {
    const app = openProposal(proposal(), {
      "POST /proposals/p1/merge": summary({
        state: "merged",
        merged_version: 4,
      }),
    })
    const shown = await screen.findByRole("region", { name: "Proposal" })
    expect(shown).toHaveTextContent("1 panel added1 panel changed")
    expect(
      within(shown).getByRole("list", { name: "Panels" })
    ).toHaveTextContent("ErrorsAddedLatencyChangedUnit changed")
    expect(
      within(shown).getByRole("link", { name: "Preview version 4" })
    ).toHaveAttribute("href", "/proposals/p1/preview")
    await app.user.click(
      within(shown).getByRole("button", { name: "Spec diff" })
    )
    const tabs = screen.getByRole("tablist", { name: "Evidence rail" })
    expect(
      within(tabs).getByRole("tab", { name: "Spec diff" })
    ).toHaveAttribute("aria-selected", "true")
    expect(
      await screen.findByText("ObserveSpec · api · v3 → v4")
    ).toBeInTheDocument()
    await app.user.click(within(shown).getByRole("button", { name: "Preview" }))
    await app.user.click(
      within(shown).getByRole("button", { name: "Apply as version 4" })
    )
    await waitFor(() =>
      expect(app.sent("POST", "/proposals/p1/merge")[0]?.body).toEqual({
        revision: 2,
      })
    )
    expect(await screen.findByText("Applied as version 4")).toBeInTheDocument()
  })

  it("asks before discarding", async () => {
    const app = openProposal(proposal(), {
      "POST /proposals/p1/discard": summary({ state: "discarded" }),
    })
    const shown = await screen.findByRole("region", { name: "Proposal" })
    await app.user.click(within(shown).getByRole("button", { name: "Discard" }))
    const confirm = within(shown).getByRole("group", {
      name: "Discard the proposal",
    })
    await app.user.click(
      within(confirm).getByRole("button", { name: "Keep it" })
    )
    expect(
      within(shown).queryByRole("group", { name: "Discard the proposal" })
    ).not.toBeInTheDocument()
    await app.user.click(within(shown).getByRole("button", { name: "Discard" }))
    await app.user.click(
      within(
        within(shown).getByRole("group", { name: "Discard the proposal" })
      ).getByRole("button", { name: "Discard" })
    )
    expect(
      await screen.findByText("Discarded the proposal")
    ).toBeInTheDocument()
    expect(app.sent("POST", "/proposals/p1/discard")).toHaveLength(1)
  })

  it("explains why applying is blocked", async () => {
    openProposal(proposal({ mergeability: "behind_conflicting" }))
    const shown = await screen.findByRole("region", { name: "Proposal" })
    expect(
      within(shown).getByRole("button", { name: "Apply as version 4" })
    ).toHaveAttribute("aria-disabled", "true")
    expect(
      within(shown).getByText(/^The dashboard changed since this proposal/)
    ).toBeInTheDocument()
    expect(
      within(shown).getByRole("link", { name: "Open proposal" })
    ).toBeInTheDocument()
  })

  it.each<[string, Partially<Proposal>, string]>([
    [
      "applied",
      { state: "merged", merged_version: 4, allowed_actions: [] },
      "Applied as version 4",
    ],
    [
      "discarded",
      { state: "discarded", allowed_actions: [], closed_by: lin },
      "Nothing changed on the dashboard.",
    ],
    [
      "waiting for editors",
      {
        waiting_for: { kind: "editors", person: lin },
        awaits: "editors",
        allowed_actions: ["discard"],
      },
      "Waiting for Lin",
    ],
  ])("shows a proposal that is %s", async (_state, patch, text) => {
    openProposal(proposal(patch))
    const request = await screen.findByRole("region", { name: "Request r1" })
    expect((await within(request).findAllByText(text)).length).toBeGreaterThan(
      0
    )
  })

  it("sends an edited request as a new revise run", async () => {
    const next = run({
      id: "r2",
      status: "queued",
      state: "queued",
      finding: null,
      dashboard_id: "d1",
    })
    const app = openProposal(proposal(), {
      "POST /observe": { request: next },
      "GET /observe/r2": { request: next },
    })
    const shown = await screen.findByRole("region", { name: "Proposal" })
    await app.user.click(
      within(shown).getByRole("button", { name: "Edit the request" })
    )
    const field = await screen.findByLabelText(/^Edit the request\./)
    await app.user.clear(field)
    await app.user.type(field, "Add a saturation panel too")
    await app.user.keyboard("{Control>}{Enter}{/Control}")
    await waitFor(() =>
      expect(app.sent("POST", "/observe")[0]?.body).toMatchObject({
        prompt: "Add a saturation panel too",
        dashboard_id: "d1",
        chat_id: "c1",
      })
    )
  })
})
