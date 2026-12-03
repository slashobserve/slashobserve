import { screen, waitFor, within } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { completing, fixture } from "@/test/api-fixtures"
import { redactedRun } from "@/test/agent-request"
import { renderWithProviders } from "@/test/render"

import { RequestTurn, workingText, type TurnSummary } from "./request-turn"

const fetchMock = vi.hoisted(() => vi.fn())

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "viewer-1" } }),
}))

const failed: TurnSummary = {
  id: "a77cc709-1b2c-4d3e-8f4a-5b6c7d8e9f01",
  intent: "apply",
  investigation: false,
  redacted: false,
  base_version: 1,
  comment_id: null,
  prompt: "Add a latency panel",
  status: "failed",
  state: "failed",
  result_kind: "none",
  allowed_actions: ["retry"],
  dashboard_id: null,
  result_version: null,
  error: "the agent stopped",
  panel_id: null,
  requested_by: { id: "someone-else", name: "Grace" },
  created_at: "2026-11-06T10:00:00Z",
  started_at: "2026-11-06T10:00:01Z",
  finished_at: "2026-11-06T10:01:00Z",
  failure_code: "no_progress",
  build: null,
  build_saved_at: null,
  continues_id: null,
  continued_by: null,
  retried_by: null,
  continue_note: null,
}

function renderTurn(summary: TurnSummary) {
  return renderWithProviders(
    <RequestTurn summary={summary} loadSteps={false} onRetried={vi.fn()} />,
    { route: { path: "/", url: "/" } }
  )
}

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal("fetch", completing(fetchMock))
  return () => vi.unstubAllGlobals()
})

describe("RequestTurn", () => {
  it("offers Try again to a failed turn from its summary without loading the request", async () => {
    renderTurn(failed)
    expect(
      await screen.findByRole("button", { name: "Try again" })
    ).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it("offers no Try again when the summary allows none", async () => {
    renderTurn({ ...failed, allowed_actions: [] })
    expect(await screen.findByRole("alert")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull()
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe("RequestTurn with a build saved before the run finished", () => {
  const saved: TurnSummary = {
    ...failed,
    requested_by: { id: "viewer-1", name: "Ada" },
    dashboard_id: "d1",
    result_kind: "partial_version",
    result_version: 1,
    allowed_actions: [],
    build: null,
  }

  beforeEach(() => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        new Response(
          JSON.stringify({
            dashboard: { id: "d1" },
            version: {
              version: 1,
              summary: "5 of 8 panels",
              spec: {
                specVersion: "0",
                title: "Shop",
                time: { from: "now-1h", to: "now" },
                panels: [],
              },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    )
  })

  it("offers Add the missing panels while it is the latest turn", async () => {
    renderWithProviders(
      <RequestTurn summary={saved} loadSteps onRetried={vi.fn()} latest />,
      { route: { path: "/", url: "/" } }
    )
    expect(
      await screen.findByRole("button", { name: "Add the missing panels" })
    ).toBeInTheDocument()
  })

  it("drops the button once a later turn exists", async () => {
    renderWithProviders(
      <RequestTurn
        summary={saved}
        loadSteps
        onRetried={vi.fn()}
        latest={false}
      />,
      { route: { path: "/", url: "/" } }
    )
    expect(
      await screen.findByText(/saved before the run finished/)
    ).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Add the missing panels" })
    ).toBeNull()
  })
})

describe("RequestTurn while a run settles", () => {
  const answered: TurnSummary = {
    ...failed,
    intent: "apply",
    base_version: null,
    comment_id: null,
    status: "succeeded",
    state: "succeeded",
    result_kind: "observation",
    allowed_actions: [],
    failure_code: null,
    error: null,
  }

  function serve(detail: object) {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        new Response(JSON.stringify({ request: detail }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    )
  }

  it("does not describe a stale running read as a run with no steps", async () => {
    serve({
      ...answered,
      status: "running",
      state: "running",
      steps: [],
      finding: null,
    })
    renderTurn(answered)
    expect(
      await screen.findByRole("button", { name: "Steps" })
    ).toBeInTheDocument()
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(screen.queryByText("No steps recorded")).toBeNull()
    expect(screen.queryByText(/finished without a dashboard/)).toBeNull()
  })

  it("offers Re-run once, on the answer card", async () => {
    const detail = redactedRun({
      id: "c4d5e6f7-1b2c-4d3e-8f4a-5b6c7d8e9f09",
      kind: "build",
      redacted: false,
      dashboard_id: null,
      status: "succeeded",
      state: "succeeded",
      result_kind: "answer",
      allowed_actions: ["rerun"],
      requested_by: { kind: "user", id: "viewer-1", name: "Ada" },
      finished_at: "2026-11-21T10:01:00Z",
      finding: fixture(componentSchemas.Finding, {
        id: "f1",
        title: "Checkout",
        markdown: "Checkout is fine.",
        from: "2026-11-21T09:00:00Z",
        to: "2026-11-21T10:00:00Z",
      }),
    })
    serve(detail)
    renderTurn({ ...answered, ...detail })
    expect(
      await screen.findByRole("button", { name: "Re-run" })
    ).toBeInTheDocument()
    expect(screen.getAllByRole("button", { name: "Re-run" })).toHaveLength(1)
  })

  it("puts the versions in the newest card's header, folds the older run and swaps the answer for Compare", async () => {
    const older = "c4d5e6f7-1b2c-4d3e-8f4a-5b6c7d8e9f10"
    const newer = "c4d5e6f7-1b2c-4d3e-8f4a-5b6c7d8e9f11"
    const versions = [
      {
        id: older,
        state: "succeeded" as const,
        from: "2026-11-20T09:00:00Z",
        to: "2026-11-20T10:00:00Z",
        as_of: null,
        created_at: "2026-11-21T09:00:00Z",
      },
      {
        id: newer,
        state: "succeeded" as const,
        from: "2026-11-21T09:00:00Z",
        to: "2026-11-21T10:00:00Z",
        as_of: null,
        created_at: "2026-11-21T10:00:00Z",
      },
    ]
    const run = (id: string) =>
      redactedRun({
        id,
        kind: "build",
        redacted: false,
        dashboard_id: null,
        status: "succeeded",
        state: "succeeded",
        result_kind: "answer",
        requested_by: { kind: "user", id: "viewer-1", name: "Ada" },
        finished_at: "2026-11-21T10:01:00Z",
        allowed_actions: ["rerun"],
        versions,
        finding: fixture(componentSchemas.Finding, {
          id: `f-${id}`,
          title: "Checkout",
          markdown: "Checkout is fine.",
          from: "2026-11-21T09:00:00Z",
          to: "2026-11-21T10:00:00Z",
        }),
      })
    fetchMock.mockImplementation((input: Request | string) => {
      const path = new URL(
        input instanceof Request ? input.url : input,
        "http://localhost"
      ).pathname
      const body = { request: run(path.endsWith(older) ? older : newer) }
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    })
    const { container } = renderTurn({ ...answered, ...run(older) })
    await waitFor(() => expect(container).toBeEmptyDOMElement())
    const { user } = renderTurn({ ...answered, ...run(newer) })
    const tabs = await screen.findByRole("tablist", { name: "Versions" })
    expect(within(tabs).getAllByRole("tab")).toHaveLength(3)
    expect(screen.getByText("2 runs of this question")).toBeInTheDocument()
    expect(await screen.findByText("Checkout is fine.")).toBeInTheDocument()

    await user.click(within(tabs).getByRole("tab", { name: "Compare" }))
    expect(screen.queryByText("Checkout is fine.")).toBeNull()
    expect(screen.getByRole("button", { name: "Re-run" })).toBeInTheDocument()
  })

  it("waits for the answer instead of saying nothing was produced", async () => {
    serve({ ...answered, steps: [{ id: "s1" }], finding: null })
    renderTurn(answered)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(screen.queryByText(/finished without a dashboard/)).toBeNull()
  })
})

const build: TurnSummary["build"] = {
  saves: 1,
  panels: 1,
  planned_panels: 4,
  title: "Checkout",
  updated_at: "2026-11-06T10:00:30Z",
}

describe("RequestTurn moving the chat page with its run", () => {
  const requestId = "b1c2d3e4-1b2c-4d3e-8f4a-5b6c7d8e9f02"
  const dashboardId = "d1c2d3e4-1b2c-4d3e-8f4a-5b6c7d8e9f03"
  const chatId = "c1c2d3e4-1b2c-4d3e-8f4a-5b6c7d8e9f04"
  const queued: TurnSummary = {
    ...failed,
    id: requestId,
    intent: "ask",
    base_version: null,
    requested_by: { id: "viewer-1", name: "Ada" },
    status: "queued",
    state: "queued",
    allowed_actions: [],
    error: null,
    failure_code: null,
    finished_at: null,
  }

  function serveRun(run: object) {
    fetchMock.mockImplementation((input: Request | string) => {
      const path = new URL(
        input instanceof Request ? input.url : input,
        "http://localhost"
      ).pathname
      const body = path.startsWith("/api/v1/chats/")
        ? { chat: { id: chatId, dashboard_id: dashboardId }, turns: [] }
        : { request: { ...queued, steps: [], chat_id: chatId, ...run } }
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    })
  }

  function renderOnChatPage(summary: TurnSummary) {
    return renderWithProviders(
      <RequestTurn summary={summary} loadSteps={false} onRetried={vi.fn()} />,
      {
        route: {
          path: "/c/$requestId",
          url: `/c/${requestId}`,
        },
      }
    )
  }

  it("opens the build page when the run it watched saves a first panel", async () => {
    serveRun({ status: "running", state: "running", build })
    const { router } = renderOnChatPage(queued)
    await waitFor(() =>
      expect(router?.state.location.pathname).toBe(`/b/${requestId}`)
    )
  })

  it("opens the saved dashboard with its chat when the run it watched finished a build", async () => {
    serveRun({
      status: "succeeded",
      state: "succeeded",
      intent: "apply",
      result_kind: "answer",
      result_version: 1,
      dashboard_id: dashboardId,
    })
    const { router } = renderOnChatPage(queued)
    await waitFor(() =>
      expect(router?.state.location.pathname).toMatch(
        new RegExp(`^/d/${dashboardId}`)
      )
    )
    expect(router?.state.location.search).toEqual({
      tab: "chat",
      chat: chatId,
    })
  })

  it("stays on a chat page the person opened while the build runs", async () => {
    serveRun({ status: "running", state: "running", build })
    const { router } = renderOnChatPage({
      ...queued,
      status: "running",
      state: "running",
      build,
    })
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    await new Promise((settle) => setTimeout(settle, 20))
    expect(router?.state.location.pathname).toBe(`/c/${requestId}`)
  })

  it("keeps an answer on the chat page", async () => {
    serveRun({
      status: "succeeded",
      state: "succeeded",
      result_kind: "answer",
      finding: null,
    })
    const { router } = renderOnChatPage(queued)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    await new Promise((settle) => setTimeout(settle, 20))
    expect(router?.state.location.pathname).toBe(`/c/${requestId}`)
  })
})

describe("workingText", () => {
  it("does not promise a dashboard before one is being built", () => {
    expect(workingText({ dashboard_id: null, build: null }, undefined)).toBe(
      "Working on your request"
    )
  })

  it("names the dashboard being built or revised", () => {
    expect(workingText({ dashboard_id: null, build }, undefined)).toBe(
      "Building the dashboard"
    )
    expect(workingText({ dashboard_id: "d1", build: null }, undefined)).toBe(
      "Revising the dashboard"
    )
    expect(workingText({ dashboard_id: "d1", build: null }, "Checkout")).toBe(
      "Revising Checkout"
    )
  })
})
