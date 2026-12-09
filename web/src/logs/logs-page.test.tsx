import { act, screen, waitFor, within } from "@testing-library/react"
import { toast } from "sonner"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { WireFrame } from "@/dashboards/queries"
import type { DatasourceStatus } from "@/datasources/queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import {
  appAdmin,
  appEditor,
  appProblem,
  renderApp,
  type AppRoutes,
} from "@/test/app-router"
import { FakeEventSource } from "@/test/fake-event-source"
import { frame, num, str, t0 } from "@/test/panel-frames"
import { panelData, stubLayout } from "@/test/panel-render"
import { must } from "@/panels/must"
import { pageOf } from "@/test/paged"

function status(patch: Partially<DatasourceStatus>): DatasourceStatus {
  return fixture(componentSchemas.DatasourceStatus, {
    source: "file",
    healthy: true,
    health_state: "healthy",
    audience: "everyone",
    ...patch,
  })
}

const loki = status({ uid: "loki", type: "loki", name: "Loki" })
const search = status({
  uid: "es",
  type: "elasticsearch",
  name: "Search",
  index: "logs-*",
})
const ch = status({ uid: "ch", type: "clickhouse", name: "House" })
const tempo = status({ uid: "tempo", type: "tempo", name: "Tempo" })

const traceId = "0af7651916cd43dd8448eb211c80319c"

function stream(
  labels: Record<string, string>,
  time: number,
  line: string
): WireFrame {
  return frame(
    [{ name: "Time", type: "time", values: [time] }, str("Line", [line])],
    { labels }
  )
}

function lokiLines(): WireFrame[] {
  return [
    stream(
      { app: "api", level: "error", trace_id: traceId },
      t0 + 2000,
      "token refused"
    ),
    stream({ app: "api", level: "info" }, t0 + 1000, "checking token"),
  ]
}

const volume = fixture(componentSchemas.LogVolume, {
  step_ms: 60_000,
  total: 7,
  partial: false,
  buckets: [
    {
      start: new Date(t0).toISOString(),
      error: 1,
      warning: 0,
      info: 2,
      other: 0,
    },
    {
      start: new Date(t0 + 60_000).toISOString(),
      error: 0,
      warning: 1,
      info: 3,
      other: 0,
    },
  ],
})

const facets = fixture(componentSchemas.LogFacets, {
  sampled: false,
  lines_sampled: 0,
  truncated: false,
  fields: [
    {
      name: "level",
      kind: "label",
      exact: true,
      truncated: false,
      values: [
        { value: "error", count: 3 },
        { value: "info", count: 4 },
      ],
    },
  ],
})

const patterns = fixture(componentSchemas.LogPatterns, {
  source: "loki",
  lines_sampled: 0,
  lines_matched: 10,
  truncated: false,
  patterns: [
    {
      pattern: "token <*>",
      count: 8,
      sample: "token refused",
      first: new Date(t0).toISOString(),
      last: new Date(t0 + 60_000).toISOString(),
      trend: [
        { start: "a", count: 2 },
        { start: "b", count: 6 },
      ],
      level: "error",
    },
  ],
})

function open(url: string, routes: AppRoutes = {}, principal = appEditor) {
  return renderApp(url, {
    principal,
    routes: {
      "GET /datasources": pageOf("datasources", [loki, search, ch, tempo]),
      "POST /datasources/loki/query": panelData(lokiLines()),
      "POST /datasources/loki/log-volume": volume,
      "POST /datasources/loki/log-facets": facets,
      "POST /datasources/loki/log-patterns": patterns,
      "GET /datasources/loki/labels": { labels: ["app", "level"] },
      ...routes,
    },
  })
}

const query = '{app="api"}'
const lokiUrl = `/logs/loki?q=${encodeURIComponent(query)}`

function q(router: ReturnType<typeof open>["router"]): unknown {
  return (router.state.location.search as Record<string, unknown>).q
}

beforeEach(() => stubLayout(1200, 800))
afterEach(() => {
  toast.dismiss()
  localStorage.clear()
  vi.restoreAllMocks()
})

describe("logs page", () => {
  it("runs the query with its volume and field counts over the same range", async () => {
    const app = open(lokiUrl)
    const lines = await screen.findByRole("list", {
      name: "Query results log lines",
    })
    expect(
      within(lines)
        .getAllByRole("listitem")
        .map((item) => item.textContent)
    ).toEqual([
      expect.stringContaining("token refused"),
      expect.stringContaining("checking token"),
    ])
    expect(app.sent("POST", "/datasources/loki/query")[0]?.body).toEqual({
      query,
      kind: "instant",
      from: "now-1h",
      to: "now",
      timezone: "UTC",
      page_size: 50,
      page: 1,
    })
    expect(
      app.sent("POST", "/datasources/loki/log-volume")[0]?.body
    ).toMatchObject({ query, from: "now-1h", to: "now" })
    await screen.findByRole("img", {
      name: /^7 lines: 1 error, 1 warning, 5 info/,
    })
    expect(
      screen.getByRole("heading", { name: "Logs in Loki" })
    ).toBeInTheDocument()
    const fields = screen.getByRole("complementary", { name: "Fields" })
    await app.user.click(
      await within(fields).findByRole("button", { name: /level/ })
    )
    expect(
      within(fields).getByRole("group", { name: "Top values of level" })
    ).toHaveTextContent("Top 2 values")
  })

  it("opens a source with no query on every stream", async () => {
    const app = open("/logs/loki")
    await waitFor(() => expect(q(app.router)).toBe('{service_name=~".+"}'))
  })

  it("narrows the query from a field value and a level", async () => {
    const app = open(lokiUrl)
    const fields = await screen.findByRole("complementary", { name: "Fields" })
    await app.user.click(
      await within(fields).findByRole("button", { name: /level/ })
    )
    await app.user.click(
      await within(fields).findByRole("button", { name: "Include level error" })
    )
    await waitFor(() =>
      expect(q(app.router)).toBe('{app="api"} | level="error"')
    )
    await app.user.click(await screen.findByRole("button", { name: /^Error/ }))
    await waitFor(() =>
      expect(
        (app.router.state.location.search as Record<string, unknown>).levels
      ).toBe("error")
    )
  })

  it("shows a line's labels and trace and filters the query from them", async () => {
    const app = open(lokiUrl)
    const lines = await screen.findByRole("list", {
      name: "Query results log lines",
    })
    await app.user.click(
      within(lines).getByRole("button", { name: /token refused/ })
    )
    const panel = await screen.findByRole("complementary", { name: "Line" })
    expect(
      within(panel).getByRole("link", { name: `Open trace ${traceId}` })
    ).toHaveAttribute(
      "href",
      `/t/${traceId}?ds=tempo&from=${t0 + 2000 - 3_600_000}&to=${t0 + 2000 + 3_600_000}`
    )
    expect(
      within(panel).getByRole("region", { name: "Labels" })
    ).toHaveTextContent("Labels2Indexed by Loki")
    expect(
      within(panel).getByRole("region", { name: "Structured metadata" })
    ).toHaveTextContent(traceId)
    await app.user.click(
      within(panel).getByRole("button", { name: "Exclude level error" })
    )
    await waitFor(() =>
      expect(
        app.sent("POST", "/datasources/loki/query").at(-1)?.body
      ).toMatchObject({ query: '{app="api", level!="error"}' })
    )
    expect(q(app.router)).toBe(query)
    expect(
      within(screen.getByRole("list", { name: "Filters" })).getAllByRole(
        "listitem"
      )
    ).toHaveLength(1)
  })
})

describe("logs page context", () => {
  it("loads the lines around the selected one", async () => {
    const app = open(lokiUrl, {
      "POST /datasources/loki/log-context": fixture(
        componentSchemas.LogContext,
        {
          anchor: "x",
          before: {
            frames: [
              frame([
                { name: "Time", type: "time", values: [t0 + 500] },
                str("Line", ["before the line"]),
              ]),
            ],
            truncated: false,
          },
          after: {
            frames: [
              frame([
                { name: "Time", type: "time", values: [t0 + 3000] },
                str("Line", ["after the line"]),
              ]),
            ],
            truncated: true,
          },
        }
      ),
    })
    const lines = await screen.findByRole("list", {
      name: "Query results log lines",
    })
    await app.user.click(
      within(lines).getByRole("button", { name: /token refused/ })
    )
    const panel = await screen.findByRole("complementary", { name: "Line" })
    await app.user.click(
      within(panel).getByRole("button", { name: "Show context" })
    )
    expect(
      await within(panel).findByText("before the line")
    ).toBeInTheDocument()
    expect(within(panel).getByText("after the line")).toBeInTheDocument()
    expect(
      app.sent("POST", "/datasources/loki/log-context")[0]?.body
    ).toMatchObject({ query: '{app="api", level="error"}' })
    await app.user.click(within(panel).getByRole("tab", { name: "JSON" }))
    expect(
      within(panel).getByText(/"message": "token refused"/)
    ).toBeInTheDocument()
  })
})

describe("logs page patterns", () => {
  it("groups lines into patterns and filters the query to one", async () => {
    const app = open(`${lokiUrl}&view=patterns`)
    const grid = await screen.findByRole("grid", { name: "Patterns" })
    expect(within(grid).getByText("token")).toBeInTheDocument()
    await app.user.click(
      within(grid).getByRole("button", { name: "Filter out this pattern" })
    )
    await waitFor(() =>
      expect(q(app.router)).toBe('{app="api"} !~ "token .*?"')
    )
  })
})

describe("logs page live tail", () => {
  it("streams new lines and stops", async () => {
    const app = open(lokiUrl)
    await screen.findByRole("list", { name: "Query results log lines" })
    await app.user.click(screen.getByRole("button", { name: "Live tail" }))
    const tail = must(
      FakeEventSource.open().find((source) => source.url.includes("/tail?"))
    )
    expect(tail.url).toContain(
      "/api/v1/datasources/loki/tail?query=%7Bapp%3D%22api%22%7D"
    )
    const now = Date.now()
    act(() => {
      tail.emit("ready", { from: new Date(now - 1000).toISOString() })
      tail.emit("lines", {
        frames: [
          frame([
            { name: "Time", type: "time", values: [now] },
            str("Line", ["fresh line"]),
          ]),
        ],
        newest: new Date(now).toISOString(),
      })
    })
    expect(await screen.findByText("fresh line")).toBeInTheDocument()
    await app.user.click(screen.getByRole("button", { name: "Stop live tail" }))
    await waitFor(() => expect(tail.closed).toBe(true))
  })
})

describe("logs page problems", () => {
  it("explains a failed query", async () => {
    open(lokiUrl, {
      "POST /datasources/loki/query": appProblem(
        400,
        "query_invalid",
        "parse error at line 1"
      ),
    })
    expect(
      (await screen.findAllByText(/parse error at line 1/)).length
    ).toBeGreaterThan(0)
  })

  it("says when the range has no lines", async () => {
    open(lokiUrl, { "POST /datasources/loki/query": panelData([]) })
    expect(
      await screen.findByText(/^No lines in the last hour/)
    ).toBeInTheDocument()
  })

  it("words an empty day range so it reads after No lines", async () => {
    open(`${lokiUrl}&from=now-1d%2Fd&to=now-1d%2Fd`, {
      "POST /datasources/loki/query": panelData([]),
    })
    expect(await screen.findByText(/^No lines yesterday\./)).toBeInTheDocument()
  })

  it("checks KQL before Elasticsearch is asked", async () => {
    const app = open(`/logs/es?q=${encodeURIComponent("status:")}`)
    expect(
      await screen.findByText("A value is missing, column 7")
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        /Nothing ran\. Checked by the KQL parser before Elasticsearch is asked/
      )
    ).toBeInTheDocument()
    expect(app.sent("POST", "/datasources/es/query")).toHaveLength(0)
  })

  it.each([
    [
      { "GET /datasources": appProblem(500, "internal") },
      "Could not load the datasources",
    ],
    [
      { "GET /datasources": pageOf("datasources", [tempo]) },
      /^No logs datasource is configured/,
    ],
    [{}, /not a logs datasource|could not be found|No logs datasource/i],
  ])("explains a page with nothing to show (%#)", async (routes, text) => {
    open("/logs/missing", routes, appAdmin)
    expect((await screen.findAllByText(text)).length).toBeGreaterThan(0)
  })
})

describe("logs page tables", () => {
  it("shows a ClickHouse result with no log lines as a table", async () => {
    open(
      `/logs/ch?q=${encodeURIComponent("SELECT count() AS n FROM otel_logs")}`,
      {
        "POST /datasources/ch/query": panelData([frame([num("n", [42])])]),
      }
    )
    expect(
      await screen.findByText(
        "This query selects no Timestamp, so the rows show as a table."
      )
    ).toBeInTheDocument()
    expect(
      await screen.findByRole("gridcell", { name: "42" })
    ).toBeInTheDocument()
  })
})

function searchRoutes(): AppRoutes {
  return {
    "POST /datasources/es/query": panelData([
      frame([
        { name: "@timestamp", type: "time", values: [t0 + 2000, t0 + 1000] },
        str("message", ["payment failed", "payment ok"]),
        str("level", ["error", "info"]),
        str("_index", ["logs-1", "logs-1"]),
      ]),
    ]),
    "POST /datasources/es/log-volume": volume,
    "POST /datasources/es/log-facets": { ...facets, fields: [] },
    "GET /datasources/es/labels": {
      datasource: "es",
      labels: ["level", "service"],
      truncated: false,
    },
    "GET /datasources/es/labels/level/values": {
      datasource: "es",
      label: "level",
      values: ["error", "info"],
      truncated: false,
    },
  }
}

function lastQuery(app: ReturnType<typeof open>, uid: string): unknown {
  return (
    app.sent("POST", `/datasources/${uid}/query`).at(-1)?.body as
      { query?: unknown } | undefined
  )?.query
}

describe("logs page filters", () => {
  it("adds, excludes, pauses and deletes a filter on a search source", async () => {
    const app = open("/logs/es?q=*", searchRoutes())
    await screen.findByRole("list", { name: "Query results log lines" })
    await app.user.click(screen.getByRole("button", { name: "Add filter" }))
    const form = await screen.findByRole("dialog")
    await app.user.type(
      within(form).getByRole("combobox", { name: "Field" }),
      "level"
    )
    await app.user.type(within(form).getByLabelText("Value"), "error")
    await app.user.click(
      within(form).getByRole("button", { name: "Add filter", hidden: true })
    )
    await waitFor(() => expect(lastQuery(app, "es")).toBe('level:"error"'))
    const pill = await screen.findByRole("button", { name: /^Filter level/ })
    await app.user.click(pill)
    await app.user.click(await screen.findByRole("button", { name: "Exclude" }))
    await waitFor(() => expect(lastQuery(app, "es")).toBe('not level:"error"'))
    await app.user.click(screen.getByRole("button", { name: /^Filter / }))
    await app.user.click(await screen.findByRole("button", { name: "Pause" }))
    await waitFor(() => expect(lastQuery(app, "es")).toBe("*"))
    await app.user.click(screen.getByRole("button", { name: /^Filter / }))
    await app.user.click(await screen.findByRole("button", { name: "Delete" }))
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: /^Filter / })
      ).not.toBeInTheDocument()
    )
  })

  it("builds a KQL query from filter rows", async () => {
    const app = open("/logs/es?q=*", searchRoutes())
    await screen.findByRole("list", { name: "Query results log lines" })
    await app.user.click(screen.getByRole("radio", { name: "Builder" }))
    await app.user.click(
      await screen.findByRole("button", { name: "Add a filter" })
    )
    const form = await screen.findByRole("dialog")
    await app.user.type(
      within(form).getByRole("combobox", { name: "Field" }),
      "service"
    )
    await app.user.type(within(form).getByLabelText("Value"), "checkout")
    await app.user.click(
      within(form).getByRole("button", { name: "Add filter", hidden: true })
    )
    await waitFor(() => expect(q(app.router)).toBe("* and service : checkout"))
    await app.user.click(
      screen.getByRole("button", { name: "Remove filter service : checkout" })
    )
    await waitFor(() => expect(q(app.router)).toBe("*"))
    await app.user.click(
      screen.getByRole("button", { name: "Remove filter *" })
    )
    expect(await screen.findByText("No filters yet")).toBeInTheDocument()
    await app.user.click(screen.getByRole("button", { name: "Edit as KQL" }))
    expect(screen.getByRole("radio", { name: "KQL" })).toHaveAttribute(
      "aria-checked",
      "true"
    )
  })

  it("puts a picked Loki label into the stream selector", async () => {
    const app = open(lokiUrl, {
      "GET /datasources/loki/labels": {
        datasource: "loki",
        labels: ["app", "level"],
        truncated: false,
      },
      "GET /datasources/loki/labels/app/values": {
        datasource: "loki",
        label: "app",
        values: ["api", "web"],
        truncated: false,
      },
    })
    await screen.findByRole("list", { name: "Query results log lines" })
    await app.user.click(screen.getByRole("radio", { name: "Builder" }))
    const browser = await screen.findByRole("region", { name: "Label browser" })
    await app.user.click(
      await within(browser).findByRole("button", { name: "app" })
    )
    await app.user.click(
      await within(browser).findByRole("button", { name: "web" })
    )
    await app.user.click(screen.getByRole("button", { name: "Run query" }))
    await waitFor(() => expect(q(app.router)).toBe('{app="web"}'))
  })
})

describe("logs page volume", () => {
  it("zooms to buckets selected from the keyboard", async () => {
    const app = open(lokiUrl)
    const chart = await screen.findByRole("img", {
      name: /drag to select a range/,
    })
    chart.focus()
    await app.user.keyboard("{ArrowRight}{Shift>}{ArrowRight}{/Shift}")
    expect(
      await screen.findByText(/^Selected .+, 7 lines$/)
    ).toBeInTheDocument()
    await app.user.click(
      screen.getByRole("button", { name: "Zoom to selection" })
    )
    await waitFor(() =>
      expect(app.router.state.location.search).toMatchObject({
        from: new Date(t0).toISOString(),
        to: new Date(t0 + 120_000).toISOString(),
      })
    )
  })

  it("shows only the chosen levels", async () => {
    const app = open(lokiUrl)
    await screen.findByRole("img", { name: /^7 lines/ })
    const levels = must(screen.getAllByRole("group", { name: "Levels" }).at(-1))
    await app.user.click(
      within(levels).getByRole("button", { name: /^Warning/ })
    )
    await waitFor(() =>
      expect(app.router.state.location.search).toMatchObject({
        levels: "warning",
      })
    )
    expect(
      within(levels).getByRole("button", { name: /^Warning/ })
    ).toHaveAttribute("aria-pressed", "true")
    await app.user.click(within(levels).getByRole("button", { name: /^All/ }))
    await waitFor(() =>
      expect(app.router.state.location.search).not.toHaveProperty("levels")
    )
  })
})
