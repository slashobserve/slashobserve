import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import { renderWithProviders } from "@/test/render"

import { TurnFailure } from "./turn-failure"

const base = {
  id: "a77cc709-1b2c-4d3e-8f4a-5b6c7d8e9f01",
  intent: "apply" as const,
  base_version: null,
  comment_id: null,
  dashboard_id: null,
  error: "the run was canceled",
  continues_id: null,
  continued_by: null,
  retried_by: null,
  build: null,
  build_saved_at: null,
  allowed_actions: ["retry" as const],
}

function renderFailure(
  failureCode: string,
  extra: object = {},
  route = { path: "/", url: "/" }
) {
  return renderWithProviders(
    <TurnFailure
      request={{ ...base, failure_code: failureCode, ...extra }}
      onRetried={vi.fn()}
    />,
    { route }
  )
}

const usage = {
  provider: "anthropic",
  model: "m",
  input_tokens: 0,
  output_tokens: 0,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  model_calls: 40,
  repair_rounds: 0,
  tool_calls: 0,
  failed_calls: 0,
  retries: 0,
  model_ms: 0,
  tool_ms: 0,
  max_save_output_tokens: 0,
  build_saves: 0,
  renewals: 0,
  compactions: 0,
  nudges: 0,
  save_now_refusals: 0,
  stalled_turns: 0,
  one_panel_refusals: 0,
  cost_usd: null,
}

const dashboardId = "2f0f2c1e-6a53-4a35-8a0e-1d3b0d1f7a11"

describe("TurnFailure", () => {
  it("shows a stopped run as a calm status, once", async () => {
    renderFailure("canceled")
    expect(await screen.findByRole("status")).toHaveTextContent(
      "You stopped this run"
    )
    expect(screen.queryByRole("alert")).toBeNull()
    expect(screen.queryByText(/could not be built/i)).toBeNull()
    expect(screen.queryAllByText(/was canceled/i)).toHaveLength(0)
    expect(
      screen.getByRole("button", { name: "Try again" })
    ).toBeInTheDocument()
  })

  it("offers saving or continuing only while a build is left", async () => {
    renderWithProviders(
      <TurnFailure
        request={{
          ...base,
          failure_code: "canceled",
          allowed_actions: ["retry", "continue", "keep_build"],
        }}
        onRetried={vi.fn()}
      />,
      { route: { path: "/", url: "/" } }
    )
    expect(
      await screen.findByText(/Save what was built, continue it/)
    ).toBeInTheDocument()
  })

  it("says nothing was built when the run stopped before a panel", async () => {
    renderFailure("canceled")
    expect(await screen.findByText("Try again.")).toBeInTheDocument()
    expect(screen.queryByText(/Save what was built/)).toBeNull()
  })

  it("points to the retry and offers no second one", async () => {
    renderWithProviders(
      <TurnFailure
        request={{
          ...base,
          failure_code: "canceled",
          retried_by: "b11cc709-1b2c-4d3e-8f4a-5b6c7d8e9f02",
          allowed_actions: [],
        }}
        onRetried={vi.fn()}
      />,
      { route: { path: "/", url: "/" } }
    )
    expect(
      await screen.findByRole("link", { name: "Tried again in a new run" })
    ).toHaveAttribute("href", "/c/b11cc709-1b2c-4d3e-8f4a-5b6c7d8e9f02")
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull()
  })

  it("links to the dashboard from elsewhere and not from that dashboard", async () => {
    const first = renderFailure("canceled", { dashboard_id: dashboardId })
    expect(
      await screen.findByRole("link", { name: "Open dashboard" })
    ).toBeInTheDocument()
    first.unmount()
    renderFailure(
      "canceled",
      { dashboard_id: dashboardId },
      {
        path: "/d/$dashboardId/{-$slug}",
        url: `/d/${dashboardId}`,
      }
    )
    expect(await screen.findByRole("status")).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: "Open dashboard" })).toBeNull()
  })

  it("still links to the dashboard from its versions page", async () => {
    renderFailure(
      "canceled",
      { dashboard_id: dashboardId },
      {
        path: "/d/$dashboardId/versions",
        url: `/d/${dashboardId}/versions`,
      }
    )
    expect(
      await screen.findByRole("link", { name: "Open dashboard" })
    ).toBeInTheDocument()
  })

  it("keeps a real failure as an alert with its reason", async () => {
    renderFailure("no_progress")
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The dashboard could not be built"
    )
  })

  it("says in one sentence where a question failed, with no title", async () => {
    renderFailure("no_progress", {
      intent: "ask",
      kind: "build",
      error: "the agent stopped making progress",
    })
    const alert = await screen.findByRole("alert")
    expect(alert).not.toHaveTextContent(/could not be/)
    expect(alert).toHaveTextContent("The agent stopped making progress.")
    expect(
      screen.getAllByText("The agent stopped making progress.")
    ).toHaveLength(1)
  })

  it("names the step a run with steps failed at, and keeps the raw error behind Details", async () => {
    const user = userEvent.setup()
    renderFailure("rate_limited", {
      intent: "ask",
      kind: "build",
      error: "the model provider is rate limiting requests",
      steps: [
        {
          at: "2026-12-03T10:00:00Z",
          attempt: 1,
          phase: "discover",
          tool: "list_datasources",
          status: "ok",
          message: "Listed 5 datasources",
          duration_ms: 100,
        },
      ],
    })
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The model returned an error at step 2 (rate limited by the provider). Wait a minute, then try again."
    )
    const raw = screen.getByText(
      "The model provider is rate limiting requests."
    )
    expect(raw).not.toBeVisible()
    await user.click(screen.getByRole("button", { name: "Details" }))
    expect(raw).toBeVisible()
    expect(screen.getByText("Code rate_limited")).toBeVisible()
  })

  it("says what an investigation stopped at its ceiling keeps, with no Details", async () => {
    renderFailure("call_ceiling", {
      intent: "ask",
      kind: "investigate",
      error: "the investigation used every model call",
      allowed_actions: ["continue"],
      usage: {
        ...usage,
        call_ceiling: 30,
        stage: "test",
        hypotheses: [
          { id: "h1", text: "a", status: "ruled_out", evidence: ["x", "y"] },
          { id: "h2", text: "b", status: "open", evidence: ["z"] },
        ],
      },
    })
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Stopped at the 30-call ceiling in Test. H2 is still open; 3 pieces of evidence are kept."
    )
    expect(screen.queryByRole("button", { name: "Details" })).toBeNull()
  })

  it("offers to conclude an investigation stopped at its ceiling beside more calls", async () => {
    renderFailure("call_ceiling", {
      intent: "ask",
      kind: "investigate",
      allowed_actions: ["continue", "conclude"],
    })
    await screen.findByRole("alert")
    expect(
      screen.getByRole("button", { name: "Conclude with what it has" })
    ).toBeVisible()
    expect(
      screen.getByRole("button", { name: "Continue with 20 more calls" })
    ).toBeVisible()
  })

  it("offers no conclude while the server does not list it", async () => {
    renderFailure("call_ceiling", {
      intent: "ask",
      kind: "investigate",
      allowed_actions: ["continue"],
    })
    await screen.findByRole("alert")
    expect(
      screen.queryByRole("button", { name: "Conclude with what it has" })
    ).toBeNull()
  })

  it("keeps the dashboard title for an ask that built panels, whatever the viewer may do", async () => {
    renderFailure("no_progress", {
      intent: "ask",
      kind: "build",
      allowed_actions: [],
      build: {
        saves: 2,
        panels: 2,
        planned_panels: 4,
        title: null,
        updated_at: "2026-11-25T10:00:00Z",
      },
    })
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The dashboard could not be built"
    )
  })

  it("keeps the dashboard title once the build moved to a continued run", async () => {
    renderFailure("no_progress", {
      intent: "ask",
      kind: "build",
      allowed_actions: [],
      continued_by: "b11cc709-1b2c-4d3e-8f4a-5b6c7d8e9f02",
    })
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The dashboard could not be built"
    )
  })

  it("keeps a reason that adds to the explanation", async () => {
    renderFailure("no_progress", {
      error: "Stopped: the model kept reading after 12 calls without a save",
    })
    expect(
      await screen.findByText(
        "Stopped: the model kept reading after 12 calls without a save."
      )
    ).toBeInTheDocument()
  })
})
