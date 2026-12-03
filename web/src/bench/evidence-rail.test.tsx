import type { ComponentProps, ReactNode } from "react"
import { act, screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { datasourceKeys, observeKeys } from "@/api/keys"
import { narrowQuery } from "@/lib/use-narrow"
import type { ObserveRequest } from "@/observe/queries"
import { PanelHostContext } from "@/shell/side-panel"
import { componentSchemas } from "@/api/schema.zod.gen"
import { completing, fixture } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { EvidenceRail } from "./evidence-rail"
import { RailSpecDiff } from "./evidence-rail-diff"
import { useRailStore } from "./rail-store"

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "u1", role: "editor" } }),
}))

const runId = "5b0c1d2e-3f40-4a51-8b62-7c8d9e0f1a2b"

const running = {
  id: runId,
  chat_id: runId,
  prompt: "why is checkout failing?",
  status: "running",
  kind: "investigate",
  read_only: false,
  finding: null,
  from: "2026-12-02T14:00:00Z",
  to: "2026-12-02T15:00:00Z",
  steps: [
    {
      at: "2026-12-02T15:00:01Z",
      attempt: 1,
      phase: "query",
      tool: "query_range",
      status: "ok",
      message: "Read 3 series",
      duration_ms: 182,
      query: {
        datasource_uid: "prom",
        datasource_name: "Prometheus",
        text: "sum(rate(http_requests_total[1m]))",
        rows: 0,
        series: 3,
        points: 180,
        empty: false,
      },
    },
  ],
  usage: {
    focus: "h2",
    hypotheses: [
      { id: "h1", text: "A deploy broke checkout", status: "ruled_out" },
      { id: "h2", text: "The payments gateway is down", status: "open" },
    ],
  },
} as unknown as ObserveRequest

const turn = {
  id: runId,
  summary: {
    status: "running" as const,
    kind: "investigate" as const,
    result_kind: "none" as const,
    prompt: "why is checkout failing?",
    redacted: false,
  },
}

function renderRail(
  turns: ComponentProps<typeof EvidenceRail>["turns"],
  children: ReactNode = null,
  request: ObserveRequest = running
) {
  vi.stubGlobal(
    "fetch",
    completing(
      vi.fn(() =>
        Promise.resolve(
          Response.json(
            { code: "not_found", message: "not found" },
            { status: 404 }
          )
        )
      )
    )
  )
  const host = document.createElement("div")
  document.body.append(host)
  const queryClient = testQueryClient()
  queryClient.setQueryData(observeKeys.request(runId), request)
  queryClient.setQueryData(datasourceKeys.list(), { datasources: [] })
  const result = renderWithProviders(
    <PanelHostContext value={host}>
      <EvidenceRail turns={turns} enabled>
        {children}
      </EvidenceRail>
    </PanelHostContext>,
    { queryClient, route: { path: "/", url: "/" } }
  )
  return { ...result, host }
}

afterEach(() => {
  vi.unstubAllGlobals()
  useRailStore.setState({
    picked: null,
    closed: false,
    summoned: false,
    tab: null,
  })
  document.body.replaceChildren()
})

describe("EvidenceRail", () => {
  it("opens an investigation on its ledger, under a header of tabs that closes the rail", async () => {
    useRailStore.setState({ summoned: true })
    const { user, host } = renderRail([turn])

    const panel = within(host)
    expect(
      await panel.findByRole("tab", { name: "Ledger 2", selected: true })
    ).toBeInTheDocument()
    await user.click(panel.getByRole("button", { name: "Close" }))
    expect(useRailStore.getState().closed).toBe(true)
  })

  it("shows a running answer's reads and its ledger when a tab is opened", async () => {
    const { user, host } = renderRail([turn])
    act(() => useRailStore.getState().openTab("ledger"))

    const panel = within(host)
    expect(
      await panel.findByRole("tab", { name: "Ledger 2", selected: true })
    ).toBeInTheDocument()
    expect(
      panel.getByText(
        "Ruled-out rows stay: what it is not is part of the answer.",
        {
          exact: false,
        }
      )
    ).toBeInTheDocument()
    expect(panel.getByText("Testing")).toBeInTheDocument()
    expect(panel.getByText("A deploy broke checkout")).toHaveClass(
      "line-through"
    )

    await user.click(panel.getByRole("tab", { name: "Evidence 1" }))
    const steps = within(panel.getByRole("list", { name: "Steps" }))
    await user.click(steps.getByRole("button", { expanded: false }))
    expect(
      panel.getByText("sum(rate(http_requests_total[1m]))")
    ).toBeInTheDocument()
    expect(panel.getByText("Waiting on the next read")).toHaveAttribute(
      "role",
      "status"
    )
  })

  it("expands the picked evidence with its query and rows, and folds the rest to a caption", async () => {
    const finding = fixture(componentSchemas.Finding, {
      id: "f1",
      agent_request_id: runId,
      from: "2026-12-02T14:00:00Z",
      to: "2026-12-02T15:00:00Z",
      evidence: [
        {
          id: "evidence-1",
          type: "table",
          title: "Slowest checkout spans",
          datasource: "ch",
          gridPos: { x: 0, y: 0, w: 24, h: 8 },
          queries: [{ query: "SELECT span, duration FROM spans" }],
        },
        {
          id: "evidence-2",
          type: "stat",
          title: "Checkout 5xx",
          datasource: "prom",
          gridPos: { x: 0, y: 8, w: 24, h: 8 },
          queries: [{ query: "sum(rate(http_requests_total[1m]))" }],
        },
      ],
    })
    const done = {
      ...running,
      status: "succeeded",
      finding,
      usage: null,
      steps: [
        {
          at: "2026-12-02T15:00:01Z",
          attempt: 1,
          phase: "query",
          tool: "query_sql",
          status: "ok",
          message: "Read 11 rows",
          duration_ms: 182,
          query: {
            datasource_uid: "ch",
            datasource_name: "ClickHouse",
            text: "SELECT span, duration FROM spans",
            rows: 11,
            series: 0,
            points: 0,
            empty: false,
            evidence_id: "evidence-1",
          },
        },
      ],
    } as unknown as ObserveRequest
    const { user, host } = renderRail(
      [
        {
          id: runId,
          summary: {
            ...turn.summary,
            status: "succeeded",
            result_kind: "answer",
          },
        },
      ],
      null,
      done
    )
    act(() => useRailStore.getState().openTab("evidence"))

    const panel = within(host)
    expect(
      await panel.findByText("SELECT span, duration FROM spans")
    ).toBeInTheDocument()
    expect(panel.getByText("5 of 11 rows · 0.2s")).toBeInTheDocument()
    await user.click(panel.getByRole("button", { name: "Show all 11" }))
    expect(panel.getByText("11 rows · 0.2s")).toBeInTheDocument()
    expect(
      panel.getByRole("button", { name: "Copy query" })
    ).toBeInTheDocument()
    expect(panel.queryByText("sum(rate(http_requests_total[1m]))")).toBeNull()

    await user.click(
      panel.getByRole("button", { name: "Show E2: Checkout 5xx" })
    )
    expect(
      panel.getByText("sum(rate(http_requests_total[1m]))")
    ).toBeInTheDocument()
    expect(panel.queryByText("SELECT span, duration FROM spans")).toBeNull()
  })

  it("opens a bottom sheet on a phone instead of the side panel, and closes it", async () => {
    const realMatchMedia = window.matchMedia.bind(window)
    vi.stubGlobal("matchMedia", (query: string) =>
      query === narrowQuery
        ? {
            matches: true,
            media: query,
            addEventListener: () => {},
            removeEventListener: () => {},
          }
        : realMatchMedia(query)
    )
    const { user, host } = renderRail([turn])
    act(() => useRailStore.getState().openTab("ledger", runId))

    const sheet = await screen.findByRole("dialog", { name: "Evidence" })
    expect(
      within(sheet).getByRole("tab", { name: "Ledger 2", selected: true })
    ).toBeInTheDocument()
    expect(
      within(sheet).getByRole("tab", { name: "Pinned 0" })
    ).toBeInTheDocument()
    expect(host).toBeEmptyDOMElement()

    await user.click(within(sheet).getByRole("button", { name: "Close" }))
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull()
    })
    expect(useRailStore.getState().summoned).toBe(false)

    act(() => useRailStore.getState().openTab("evidence", runId))
    await screen.findByRole("dialog", { name: "Evidence" })
    await user.keyboard("{Escape}")
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull()
    })
  })

  it("hosts a proposal's Spec diff in its own tab", async () => {
    const { host } = renderRail(
      [],
      <RailSpecDiff
        requestId="r9"
        header="ObserveSpec · checkout-overview · v7 → v8"
        fallback={<p>inline diff</p>}
      >
        <p>rail diff</p>
      </RailSpecDiff>
    )
    act(() => useRailStore.getState().openTab("diff"))

    const panel = within(host)
    expect(
      await panel.findByRole("tab", { name: "Spec diff", selected: true })
    ).toBeInTheDocument()
    expect(
      panel.getByText("ObserveSpec · checkout-overview · v7 → v8")
    ).toBeInTheDocument()
    expect(await panel.findByText("rail diff")).toBeInTheDocument()
    expect(screen.queryByText("inline diff")).toBeNull()
  })
})
