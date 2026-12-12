import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import {
  appAdmin,
  appEditor,
  renderApp,
  type AppRoutes,
} from "@/test/app-router"
import { useRailStore } from "@/bench/rail-store"
import { t0 } from "@/test/panel-frames"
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

function started() {
  return fixture(componentSchemas.AgentRequest, {
    id: "r9",
    chat_id: "c1",
    status: "queued",
    state: "queued",
    finding: null,
  })
}

const chatMessages = fixture(componentSchemas.ChatMessages, {
  chat_id: "c1",
  messages: [],
  next_cursor: null,
  total_count: 0,
  read_only: false,
})

const railInitial = useRailStore.getState()

afterEach(() => useRailStore.setState(railInitial, true))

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

function signalReads(
  app: ReturnType<typeof openStart>,
  path: string
): string[] {
  return app.sent("GET", path).map((request) => request.search.toString())
}

describe("the start page", () => {
  it("lists what changed in scope and starts a question from a move", async () => {
    vi.stubGlobal("innerWidth", 2400)
    const request = started()
    const app = openStart(appEditor, {
      "POST /observe": { request },
      "GET /observe/r9": { request },
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
        turns: [request],
      }),
      "GET /chats/c1/messages": chatMessages,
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
    const request = started()
    const app = openStart(appEditor, {
      "POST /observe": { request },
      "GET /observe/r9": { request },
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
        turns: [request],
      }),
      "GET /chats/c1/messages": chatMessages,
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
      expect(app.router.state.location.pathname).toBe("/chats/c1")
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
