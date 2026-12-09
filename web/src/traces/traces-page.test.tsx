import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import { toast } from "sonner"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { PanelDataMeta, WireFrame } from "@/dashboards/queries"
import type { DatasourceStatus } from "@/datasources/queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import { must } from "@/panels/must"
import {
  appEditor,
  appProblem,
  renderApp,
  type AppRequest,
  type AppRoutes,
} from "@/test/app-router"
import { pageOf } from "@/test/paged"

function status(patch: Partially<DatasourceStatus>): DatasourceStatus {
  return fixture(componentSchemas.DatasourceStatus, {
    source: "file",
    healthy: true,
    health_state: "healthy",
    audience: "everyone",
    trace_search: true,
    ...patch,
  })
}

const tempo = status({ uid: "tempo", type: "tempo", name: "Tempo" })
const clicks = status({ uid: "ch", type: "clickhouse", name: "Clicks" })
const jaeger = status({ uid: "jaeger", type: "jaeger", name: "Jaeger" })

const now = Date.now()
const traces = [
  {
    id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    ago: 50 * 60_000,
    service: "checkout",
    span: "POST /pay",
    ms: 1800,
    spans: 40,
    errors: 2,
  },
  {
    id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    ago: 30 * 60_000,
    service: "cart",
    span: "GET /cart",
    ms: 120,
    spans: 8,
    errors: 0,
  },
  {
    id: "cccccccccccccccccccccccccccccccc",
    ago: 10 * 60_000,
    service: "ads",
    span: "GET /ads",
    ms: 15,
    spans: 3,
    errors: 0,
  },
]

function traceFrame(rows = traces): WireFrame {
  return {
    ref: "A",
    fields: [
      { name: "TraceId", type: "string", values: rows.map((row) => row.id) },
      {
        name: "StartTime",
        type: "time",
        values: rows.map((row) => now - row.ago),
      },
      {
        name: "ServiceName",
        type: "string",
        values: rows.map((row) => row.service),
      },
      { name: "SpanName", type: "string", values: rows.map((row) => row.span) },
      {
        name: "Duration",
        type: "number",
        values: rows.map((row) => row.ms * 1e6),
      },
      { name: "Spans", type: "number", values: rows.map((row) => row.spans) },
      { name: "Errors", type: "number", values: rows.map((row) => row.errors) },
    ],
  }
}

function meta(patch: Partially<PanelDataMeta> = {}): PanelDataMeta {
  return fixture(componentSchemas.DataMeta, {
    kind: "instant",
    truncated: false,
    partial: false,
    rows: 3,
    ...patch,
  })
}

const stats = {
  step_ms: 60_000,
  partial: false,
  spans: 51,
  errors: 2,
  buckets: [],
  histogram: [
    { le_ms: 100, count: 2 },
    { le_ms: 2000, count: 1 },
  ],
}

function body(request: AppRequest) {
  return request.body as {
    query: string
    page?: number
    sort?: string
    as_written?: boolean
  }
}

function open(url: string, routes: AppRoutes = {}) {
  return renderApp(url, {
    principal: appEditor,
    routes: {
      "GET /datasources": pageOf("datasources", [tempo, clicks, jaeger]),
      "GET /agent": {
        available: false,
        provider: null,
        model: null,
        effort: null,
        daily_max_cost_usd: null,
        today_cost_usd: null,
      },
      "POST /datasources/tempo/query": { frames: [traceFrame()], meta: meta() },
      "POST /datasources/ch/query": {
        frames: [traceFrame()],
        meta: meta({
          page: {
            page: 1,
            page_size: 50,
            total: 3,
            total_relation: "eq",
            has_next: false,
            has_prev: false,
          },
        }),
      },
      "POST /datasources/jaeger/query": {
        frames: [traceFrame()],
        meta: meta(),
      },
      "POST /datasources/tempo/trace-stats": stats,
      "POST /datasources/ch/trace-stats": stats,
      "GET /datasources/jaeger/labels/service/values": {
        datasource: "jaeger",
        label: "service",
        values: ["checkout", "cart"],
        truncated: false,
      },
      "GET /saved-searches": { saved_searches: [], next_cursor: null },
      ...routes,
    },
  })
}

async function grid() {
  return within(await screen.findByRole("grid", { name: "Traces" }))
}

afterEach(() => {
  toast.dismiss()
  vi.restoreAllMocks()
  localStorage.clear()
})

describe("traces page", () => {
  it("lists the matching traces with their duration, spans and status", async () => {
    const { sent } = open("/traces/tempo")
    const table = await grid()
    expect(await table.findByText("checkout")).toBeInTheDocument()
    expect(table.getByText("Failed · 2 errors")).toBeInTheDocument()
    expect(table.getAllByText("OK")).toHaveLength(2)
    expect(
      table.getByRole("link", {
        name: "Open trace aaaaaaaa, POST /pay, 1.80 seconds",
      })
    ).toHaveAttribute(
      "href",
      expect.stringContaining("/t/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
    )
    expect(
      screen.getByRole("heading", { name: "3 traces" })
    ).toBeInTheDocument()
    expect(
      await screen.findByText(
        "The tick on each bar is the 2 s p95 of all traces in this range."
      )
    ).toBeInTheDocument()
    expect(
      screen.getByRole("img", {
        name: "Duration of matching traces; the p95 of all traces is 2 s",
      })
    ).toBeInTheDocument()
    expect(body(must(sent("POST", "/datasources/tempo/query")[0])).query).toBe(
      "{}"
    )
    expect(document.title).toBe("Traces / Tempo - SlashObserve")
  })

  it("searches with the form and checks the durations first", async () => {
    const { user, router, sent } = open("/traces/tempo")
    const form = within(
      await screen.findByRole("form", { name: "Search traces" })
    )
    await user.type(form.getByLabelText("Service"), "checkout")
    await user.type(form.getByLabelText("Min span duration"), "fast")
    await user.click(screen.getByRole("button", { name: "Search traces" }))
    expect(
      form.getByText("Use a number and a unit, like 250ms or 1.5s.")
    ).toBeInTheDocument()
    await user.clear(form.getByLabelText("Min span duration"))
    await user.type(form.getByLabelText("Min span duration"), "100ms")
    await user.click(form.getByRole("checkbox", { name: "Errors only" }))
    await user.click(screen.getByRole("button", { name: "Search traces" }))
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        service: "checkout",
        min: "100ms",
        errors: "1",
      })
    )
    await waitFor(() =>
      expect(
        sent("POST", "/datasources/tempo/query").map(
          (request) => body(request).query
        )
      ).toContain(
        '{resource.service.name = "checkout" && duration >= 100ms && status = error}'
      )
    )
  })

  it("lets a written TraceQL query replace the fields", async () => {
    const { user, router } = open("/traces/tempo")
    const form = within(
      await screen.findByRole("form", { name: "Search traces" })
    )
    await user.type(form.getByLabelText("TraceQL"), '{{ name = "x" }')
    expect(form.getByLabelText("Span name")).toBeDisabled()
    expect(
      form.getByText(/This query replaces the fields above/)
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Search traces" }))
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        q: '{ name = "x" }',
      })
    )
  })

  it("explains a TraceQL mistake and offers a shorter range when Tempo refuses a long one", async () => {
    open("/traces/tempo?q=%7B%20a%20%3D%20%7D&from=now-30d", {
      "POST /datasources/tempo/query": Response.json(
        {
          error: "parse error at line 1, col 7: syntax error: unexpected $end",
          code: "invalid_query",
        },
        { status: 400 }
      ),
    })
    expect(
      await screen.findByText(
        'Invalid TraceQL at line 1, column 7 after "{ a =": unexpected end of the query.'
      )
    ).toBeInTheDocument()
  })

  it("offers the longest range Tempo allows", async () => {
    const { user, router } = open("/traces/tempo?from=now-30d", {
      "POST /datasources/tempo/query": Response.json(
        {
          error: "Tempo searches at most 7 days at a time",
          code: "invalid_query",
        },
        { status: 400 }
      ),
    })
    await user.click(await screen.findByRole("button", { name: "Last 7 days" }))
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        from: "now-7d",
        to: "now",
      })
    )
  })

  it.each([
    [{ partial: false }, /^No traces match in /],
    [
      { partial: true },
      /^Tempo stopped searching at its time limit before it found a trace/,
    ],
  ])("says when no trace matches (%j)", async (patch, text) => {
    open("/traces/tempo", {
      "POST /datasources/tempo/query": {
        frames: [],
        meta: meta({ ...patch, rows: 0 }),
      },
    })
    expect(await screen.findByText(text)).toBeInTheDocument()
  })

  it("explains that a range in the future cannot match", async () => {
    const { sent } = open("/traces/tempo?from=now%2B1h&to=now%2B2h")
    expect(
      await screen.findByText(/This time range starts in the future/)
    ).toBeInTheDocument()
    expect(sent("POST", "/datasources/tempo/query")).toHaveLength(0)
  })

  it("marks a page Tempo cut short and offers to keep only what it covers", async () => {
    const { user, router } = open("/traces/tempo", {
      "POST /datasources/tempo/query": {
        frames: [traceFrame()],
        meta: meta({ partial: true }),
      },
    })
    expect(
      await screen.findByText(
        /^Tempo stopped searching at its time limit, so some matching traces may be missing\. The 3 found cover/
      )
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: /^Keep only / }))
    await waitFor(() =>
      expect(router.state.location.search).toHaveProperty(
        "to",
        new Date(now - must(traces[2]).ago).toISOString()
      )
    )
  })

  it("reports failed stats without hiding the traces", async () => {
    open("/traces/tempo", {
      "POST /datasources/tempo/trace-stats": appProblem(
        502,
        "upstream",
        "stats backend down"
      ),
    })
    expect(await screen.findByText(/^Stats failed:/)).toBeInTheDocument()
    expect(await (await grid()).findByText("checkout")).toBeInTheDocument()
  })

  it("selects traces on the chart, compares them and narrows the search", async () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
      DOMRect.fromRect({ x: 0, y: 0, width: 600, height: 300 })
    )
    const { user, router, sent } = open("/traces/tempo", {
      "POST /datasources/tempo/trace-compare": {
        selected: { requested: 1, read: 1 },
        baseline: { requested: 2, read: 2 },
        attributes: 30,
        partial: false,
        truncated: false,
        differences: [
          {
            attribute: "span.db.system",
            value: "postgres",
            selected_share: 1,
            baseline_share: 0,
            selected_count: 1,
            baseline_count: 0,
          },
          {
            attribute: "span.retry",
            value: "true",
            selected_share: 0.5,
            baseline_share: 0.4,
            selected_count: 1,
            baseline_count: 1,
          },
        ],
      },
    })
    await (await grid()).findByText("checkout")
    const chart = must(
      screen.getByRole("img", { name: /^Duration of matching traces/ })
        .parentElement ?? undefined
    )
    fireEvent.pointerDown(chart, {
      button: 0,
      clientX: 1,
      clientY: 1,
      pointerId: 1,
    })
    fireEvent.pointerMove(chart, { clientX: 599, clientY: 299, pointerId: 1 })
    fireEvent.pointerUp(chart, { clientX: 599, clientY: 299, pointerId: 1 })
    expect(
      await screen.findByRole("heading", { name: "3 selected traces" })
    ).toBeInTheDocument()
    expect(screen.getByText(/^Showing only the selection/)).toBeInTheDocument()
    expect(
      screen.getByRole("group", { name: "Selection on the chart" })
    ).toBeInTheDocument()

    await user.click(
      screen.getByRole("button", { name: "Clear the selection" })
    )
    fireEvent.pointerDown(chart, {
      button: 0,
      clientX: 1,
      clientY: 1,
      pointerId: 1,
    })
    fireEvent.pointerMove(chart, { clientX: 599, clientY: 80, pointerId: 1 })
    fireEvent.pointerUp(chart, { clientX: 599, clientY: 80, pointerId: 1 })
    expect(
      await screen.findByRole("heading", { name: "1 selected trace" })
    ).toBeInTheDocument()
    const floor = screen.getByRole("button", {
      name: /^Move the duration floor/,
    })
    floor.focus()
    await user.keyboard("{ArrowUp}{ArrowDown}")

    const compare = within(
      await screen.findByRole("region", {
        name: "What is different about the selected traces",
      })
    )
    expect(await compare.findByText("postgres")).toBeInTheDocument()
    expect(
      compare.getByText(
        /^Attribute values that appear far more often in the 1 selected traces than in the other 2/
      )
    ).toBeInTheDocument()
    expect(
      sent("POST", "/datasources/tempo/trace-compare")[0]?.body
    ).toMatchObject({ selected: [must(traces[0]).id] })
    await user.click(
      compare.getByRole("button", {
        name: "Filter the search to db.system = postgres",
      })
    )
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        q: '{span.db.system = "postgres"}',
      })
    )
  })

  it("keeps only the selected durations in the search", async () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
      DOMRect.fromRect({ x: 0, y: 0, width: 600, height: 300 })
    )
    const { user, router } = open("/traces/jaeger")
    await (await grid()).findByText("checkout")
    const chart = must(
      screen.getByRole("img", { name: /^Duration of matching traces/ })
        .parentElement ?? undefined
    )
    fireEvent.pointerDown(chart, {
      button: 0,
      clientX: 1,
      clientY: 1,
      pointerId: 1,
    })
    fireEvent.pointerMove(chart, { clientX: 599, clientY: 299, pointerId: 1 })
    fireEvent.pointerUp(chart, { clientX: 599, clientY: 299, pointerId: 1 })
    await user.click(
      await screen.findByRole("button", { name: "Keep only the selection" })
    )
    await waitFor(() =>
      expect(router.state.location.search).toHaveProperty("min", "1ms")
    )
    expect(
      screen.queryByRole("region", {
        name: "What is different about the selected traces",
      })
    ).not.toBeInTheDocument()
  })

  it("sorts all matching ClickHouse traces on the server", async () => {
    const { user, router, sent } = open("/traces/ch")
    const table = await grid()
    await table.findByText("checkout")
    expect(
      screen.getByText(
        "Slowest first. Click a column to sort all matching traces."
      )
    ).toBeInTheDocument()
    await user.click(table.getByRole("button", { name: "Spans" }))
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({ sort: "spans" })
    )
    await waitFor(() =>
      expect(
        sent("POST", "/datasources/ch/query").map(
          (request) => body(request).sort
        )
      ).toContain("Spans")
    )
  })

  it("sorts a Tempo page in the browser", async () => {
    const { user } = open("/traces/tempo")
    const table = await grid()
    await table.findByText("checkout")
    await user.click(table.getByRole("button", { name: "Root service" }))
    expect(
      screen.getByText("Root service A to Z. Click a column to sort this page.")
    ).toBeInTheDocument()
    const services = table
      .getAllByText(/^(checkout|cart|ads)$/)
      .map((cell) => ({
        row: Number(
          cell.closest("[aria-rowindex]")?.getAttribute("aria-rowindex")
        ),
        service: cell.textContent,
      }))
      .sort((a, b) => a.row - b.row)
      .map((cell) => cell.service)
    expect(services).toEqual(["ads", "cart", "checkout"])
  })

  it("suggests services from a Jaeger source", async () => {
    const { user } = open("/traces/jaeger")
    const form = within(
      await screen.findByRole("form", { name: "Search traces" })
    )
    await user.click(form.getByLabelText("Service"))
    await user.click(await screen.findByRole("option", { name: "cart" }))
    expect(form.getByLabelText("Service")).toHaveValue("cart")
    expect(form.getByLabelText("Search")).toBeInTheDocument()
  })

  it("runs ClickHouse SQL and links each trace id", async () => {
    const sqlFrame: WireFrame = {
      ref: "A",
      fields: [
        {
          name: "TraceId",
          type: "string",
          values: [must(traces[0]).id, "not-an-id"],
        },
        { name: "Duration", type: "number", values: [2e6, 1e6] },
      ],
    }
    const { user, router, sent } = open("/traces/ch", {
      "POST /datasources/ch/query": (request: AppRequest) =>
        body(request).as_written === true
          ? { frames: [sqlFrame], meta: meta({ rows: 2 }) }
          : { frames: [traceFrame()], meta: meta() },
    })
    await (await grid()).findByText("checkout")
    await user.click(screen.getByRole("radio", { name: "SQL" }))
    await user.click(await screen.findByRole("button", { name: "Run query" }))
    await waitFor(() =>
      expect(router.state.location.search).toHaveProperty(
        "q",
        expect.stringMatching(/^SELECT TraceId/)
      )
    )
    expect(
      await screen.findByRole("link", { name: must(traces[0]).id })
    ).toBeInTheDocument()
    expect(screen.getByText("not-an-id")).toBeInTheDocument()
    expect(
      screen.getByText("Each trace id opens its trace.")
    ).toBeInTheDocument()
    expect(
      sent("POST", "/datasources/ch/query").some(
        (request) => body(request).as_written === true
      )
    ).toBe(true)
  })

  it("lists the other sources when the address names an unknown one", async () => {
    open("/traces/gone")
    expect(
      await screen.findByRole("link", { name: "Open Tempo" })
    ).toHaveAttribute("href", "/traces/tempo")
  })

  it("says when no trace source is configured", async () => {
    open("/traces/tempo", { "GET /datasources": pageOf("datasources", []) })
    expect(
      await screen.findByText(/^No traces datasource is configured/)
    ).toBeInTheDocument()
  })
})
