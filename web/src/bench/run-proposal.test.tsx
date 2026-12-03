import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { Proposal } from "@/proposals/queries"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { RailSlotContext, type RailSlot } from "./evidence-context"
import { RunProposal } from "./run-proposal"
import { useRailStore } from "./rail-store"

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: author.id } }),
}))

const proposalId = "3f2c8d1e-0b5a-4c7d-9e11-2a6b8c4d5e70"
const dashboardId = "a1b2c3d4-0b5a-4c7d-9e11-2a6b8c4d5e71"
const runId = "7c1f0a52-9d3e-4a8b-8f2c-1e6d5b4a3c90"
const author = {
  kind: "user" as const,
  id: "5f0a8e3c-2b7d-4e0b-a1c4-7d6f0e9b2c11",
  name: "Ada",
}
const editor = {
  kind: "user" as const,
  id: "6a1b9f4d-3c8e-4f1c-b2d5-8e7a1f0c3d22",
  name: "Grace",
}

function panel(id: string, title: string) {
  return { id, title, type: "timeseries", gridPos: { x: 0, y: 0, w: 8, h: 6 } }
}

function proposal(over: Partial<Proposal> = {}): Proposal {
  return {
    query_check: null,
    id: proposalId,
    dashboard_id: dashboardId,
    state: "open",
    title: "Add a latency row",
    revision: 1,
    base_version: 7,
    summary: "Adds a latency row",
    author,
    actor: {
      ...author,
      origin: "web",
      client: null,
      run_id: runId,
      label: "Observe Agent for Ada",
    },
    origin: "web",
    origin_client: null,
    run_id: runId,
    created_at: "2026-11-11T10:00:00Z",
    updated_at: "2026-11-11T10:00:00Z",
    closed_at: null,
    closed_by: null,
    close_reason: null,
    merged_version: null,
    behind: false,
    latest_version: 7,
    allowed_actions: ["merge", "discard"],
    awaits: "requester",
    spec: {
      specVersion: "0",
      panels: [
        panel("orders", "Orders per minute"),
        panel("errors", "Checkout 5xx"),
        panel("p95", "p95 latency by route"),
      ],
    },
    changes: [],
    diff: [
      {
        op: "add",
        path: "/panels/errors/thresholds/1",
        to: { value: 20, color: "critical" },
      },
    ],
    conflicts: [],
    mergeability: "current",
    target_version: 8,
    panel_counts: { added: 1, changed: 1, removed: 1, moved: 0 },
    panel_changes: [
      {
        id: "errors",
        title: "Checkout 5xx",
        type: "timeseries",
        change: "changed",
        fields: ["thresholds"],
        comments: null,
      },
      {
        id: "p95",
        title: "p95 latency by route",
        type: "timeseries",
        change: "added",
        fields: [],
        comments: null,
      },
      {
        id: "spans",
        title: "Error spans",
        type: "table",
        change: "removed",
        fields: [],
        comments: 2,
      },
    ],
    waiting_for: { kind: "requester", person: author },
    ...over,
  }
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  })
}

const chatId = "8d2e1b63-0e4f-4b9c-9a3d-2f7e6c5b4d01"

const run = {
  id: runId,
  chat_id: chatId,
  prompt: "Add a latency row",
  intent: "ask",
  base_version: null,
  comment_id: null,
  dashboard_id: dashboardId,
  status: "succeeded",
  state: "succeeded",
  result_kind: "proposal",
  proposal_id: proposalId,
  requested_by: author,
  read_only: false,
  redacted: false,
}

function mockServer(shown: Proposal) {
  const posts: string[] = []
  const bodies: unknown[] = []
  vi.stubGlobal(
    "fetch",
    completing(
      vi.fn((request: Request) => {
        const { pathname } = new URL(request.url)
        if (request.method === "POST" && pathname === "/api/v1/observe") {
          posts.push(pathname)
          return request
            .clone()
            .json()
            .then((body) => {
              bodies.push(body)
              return json({ request: { ...run, id: crypto.randomUUID() } }, 202)
            })
        }
        if (request.method === "POST") {
          posts.push(pathname)
          return Promise.resolve(
            json({ ...shown, state: "discarded", closed_by: author })
          )
        }
        if (pathname === `/api/v1/proposals/${proposalId}`) {
          return Promise.resolve(json(shown))
        }
        if (pathname === `/api/v1/observe/${runId}`) {
          return Promise.resolve(json({ request: run }))
        }
        if (pathname === `/api/v1/chats/${chatId}`) {
          return Promise.resolve(
            json({
              chat: { id: chatId, read_only: false, last_turn: null },
              turns: [],
            })
          )
        }
        if (pathname === "/api/v1/agent") {
          return Promise.resolve(json({ available: true }))
        }
        if (pathname === `/api/v1/dashboards/${dashboardId}/versions/7`) {
          return Promise.resolve(
            json({
              dashboard: { id: dashboardId, title: "Checkout overview" },
              version: { version: 7, spec: { specVersion: "0", panels: [] } },
            })
          )
        }
        return Promise.resolve(
          json({ error: "unexpected", code: "unexpected" }, 500)
        )
      })
    )
  )
  return { posts, bodies }
}

afterEach(() => {
  vi.unstubAllGlobals()
  useRailStore.setState({ tab: "evidence", summoned: false, closed: false })
})

describe("RunProposal", () => {
  it("draws a ready proposal as a mini dashboard with the removal and the person's buttons", async () => {
    const { posts } = mockServer(proposal())
    const { user } = renderWithProviders(
      <RunProposal
        proposalId={proposalId}
        dashboardTitle="Checkout overview"
      />,
      { route: { path: "/", url: "/" } }
    )
    const card = await screen.findByRole("region", { name: "Proposal" })
    await within(card).findByText("1 panel added")
    expect(card).toHaveTextContent("Checkout overview · version 7 → 8")
    const tiles = within(
      within(card).getByRole("list", { name: "Panels" })
    ).getAllByRole("listitem")
    expect(tiles.map((tile) => tile.textContent)).toEqual([
      "Orders per minute",
      "Checkout 5xxChangedThreshold 20 added",
      "p95 latency by routeAdded",
      "Error spansRemovedNot in version 8",
    ])
    expect(card).toHaveTextContent(
      "This removes the panel “Error spans” and its 2 comments. They stay in version 7."
    )
    expect(card).toHaveTextContent("Nothing changes until you apply.")

    await within(card).findByRole("button", { name: "Edit the request" })
    const buttons = within(card)
      .getAllByRole("button")
      .map((button) => button.textContent)
    expect(buttons).toEqual([
      "Preview",
      "Spec diff",
      "Apply as version 8",
      "Discard",
      "Edit the request",
    ])

    await user.click(within(card).getByRole("button", { name: "Discard" }))
    expect(posts).toEqual([])
    const confirm = within(card).getByRole("group", {
      name: "Discard the proposal",
    })
    await user.click(within(confirm).getByRole("button", { name: "Discard" }))
    await waitFor(() =>
      expect(posts).toEqual([`/api/v1/proposals/${proposalId}/discard`])
    )
  })

  it("edits the request in the proposal's row and sends it as a new revise run", async () => {
    const { posts, bodies } = mockServer(proposal())
    const { user } = renderWithProviders(
      <RunProposal
        proposalId={proposalId}
        dashboardTitle="Checkout overview"
      />,
      { route: { path: "/", url: "/" } }
    )
    const card = await screen.findByRole("region", { name: "Proposal" })
    await user.click(
      await within(card).findByRole("button", { name: "Edit the request" })
    )
    const field = within(card).getByRole("textbox")
    expect(field).toHaveValue("Add a latency row")
    expect(
      within(card).queryByRole("button", { name: "Apply as version 8" })
    ).toBeNull()
    await user.clear(field)
    await user.type(field, "Add a p95 latency row")
    await user.click(
      within(card).getByRole("button", { name: "Send as a new run" })
    )
    await waitFor(() => expect(posts).toEqual(["/api/v1/observe"]))
    expect(bodies[0]).toMatchObject({
      kind: "revise",
      prompt: "Add a p95 latency row",
      dashboard_id: dashboardId,
      chat_id: chatId,
    })
    expect(
      await within(card).findByRole("button", { name: "Apply as version 8" })
    ).toBeVisible()
  })

  it("shows the Spec diff inline where no rail hosts it", async () => {
    mockServer(proposal())
    const { user } = renderWithProviders(
      <RunProposal
        proposalId={proposalId}
        dashboardTitle="Checkout overview"
      />,
      { route: { path: "/", url: "/" } }
    )
    const card = await screen.findByRole("region", { name: "Proposal" })
    await user.click(
      await within(card).findByRole("button", { name: "Spec diff" })
    )
    expect(
      within(card).getByRole("button", { name: "Spec diff" })
    ).toHaveAttribute("aria-pressed", "true")
    expect(within(card).queryByRole("list", { name: "Panels" })).toBeNull()
    expect(await within(card).findByText(/field by field/)).toBeVisible()
  })

  it("registers the Spec diff with the rail and opens its tab", async () => {
    mockServer(proposal())
    const register = vi.fn(() => () => {})
    const slot: RailSlot = { target: null, shown: null, register }
    const { user } = renderWithProviders(
      <RailSlotContext value={slot}>
        <RunProposal
          proposalId={proposalId}
          dashboardTitle="Checkout overview"
        />
      </RailSlotContext>,
      { route: { path: "/", url: "/" } }
    )
    const card = await screen.findByRole("region", { name: "Proposal" })
    await waitFor(() =>
      expect(register).toHaveBeenCalledWith({
        requestId: runId,
        header: "ObserveSpec · checkout-overview · v7 → v8",
      })
    )
    await user.click(within(card).getByRole("button", { name: "Spec diff" }))
    expect(useRailStore.getState()).toMatchObject({
      tab: "diff",
      summoned: true,
    })
  })

  it("names the dashboard and the role on a proposal that waits for an editor", async () => {
    mockServer(
      proposal({
        awaits: "editors",
        allowed_actions: ["discard"],
        waiting_for: { kind: "editors", person: editor },
      })
    )
    renderWithProviders(
      <RunProposal proposalId={proposalId} dashboardTitle="Payments" />,
      { route: { path: "/", url: "/" } }
    )
    const card = await screen.findByRole("region", { name: "Proposal" })
    expect(
      await within(card).findByText(
        "You can comment on Payments but not edit it, so the proposal went to Grace, its editor, and to their Inbox."
      )
    ).toBeVisible()
    expect(
      within(card)
        .getAllByRole("link")
        .concat(within(card).getAllByRole("button"))
        .map((control) => control.textContent)
    ).toEqual(["Open proposal", "Withdraw"])
    expect(within(card).queryByText(/Apply/)).toBeNull()
  })
})
