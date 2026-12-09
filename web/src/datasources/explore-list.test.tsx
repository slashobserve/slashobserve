import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"
import {
  appAdmin,
  appProblem,
  appViewer,
  renderApp,
  type AppRoutes,
} from "@/test/app-router"

import { useSourceMemory } from "./datasource-memory"
import type { DatasourceStatus } from "./queries"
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
  audience: "admins",
  healthy: false,
  health_state: "failing",
  message: "refused",
})
const audit = status({
  uid: "slashobserve-audit",
  type: "opensearch",
  name: "Audit trail",
  source: "builtin",
})
const tempo = status({
  uid: "tempo",
  type: "tempo",
  name: "Tempo",
  trace_search: true,
})
const jaeger = status({
  uid: "jaeger",
  type: "jaeger",
  name: "Jaeger",
  trace_search: true,
})
const prom = status({ uid: "prom", type: "prometheus", name: "Prom" })
const all = [loki, search, audit, tempo, jaeger, prom]

function services(names: Record<string, string[]>) {
  return ({ path }: { path: string }) => {
    const uid = path.split("/")[2] ?? ""
    const listed = names[uid]
    if (listed === undefined) return appProblem(502, "upstream")
    return {
      datasource: uid,
      signal: "logs",
      field: "service.name",
      window_seconds: 3600,
      services: listed,
      truncated: listed.length > 4,
    }
  }
}

function explore(url: string, routes: AppRoutes = {}, principal = appAdmin) {
  return renderApp(url, {
    principal,
    routes: {
      "GET /datasources": pageOf("datasources", all),
      "GET /datasources/loki/services": services({
        loki: ["checkout", "cart", "ads", "email", "quote"],
      }),
      "GET /datasources/es/services": services({}),
      "GET /datasources/tempo/services": services({ tempo: [] }),
      "GET /datasources/jaeger/services": services({ jaeger: ["frontend"] }),
      "GET /saved-searches": {
        saved_searches: [],
        next_cursor: null,
        total_count: 0,
      },
      ...routes,
    },
  })
}

afterEach(() => {
  localStorage.clear()
  useSourceMemory.setState({ logs: [], traces: [], metrics: [] })
})

describe("explore source lists", () => {
  it("lists log sources with their language, health and services, and filters them", async () => {
    const { user } = explore("/logs")
    const grid = within(await screen.findByRole("grid", { name: "Sources" }))
    expect(await grid.findByRole("link", { name: "Loki" })).toHaveAttribute(
      "href",
      "/logs/loki"
    )
    expect(grid.getByText("LogQL")).toBeInTheDocument()
    expect(grid.queryByText("Audit trail")).not.toBeInTheDocument()
    expect(await grid.findByText("Services unavailable")).toBeInTheDocument()

    const lokiServices = within(
      await grid.findByRole("list", { name: "Services" })
    )
    expect(
      lokiServices.getAllByRole("link").map((link) => link.textContent)
    ).toEqual(["checkout", "cart", "ads"])
    await user.click(lokiServices.getByRole("button", { name: "+2 more" }))
    expect(lokiServices.getByText("quote")).toBeInTheDocument()
    expect(
      lokiServices.getByText("More exist than are listed")
    ).toBeInTheDocument()
    await user.click(lokiServices.getByRole("button", { name: "Show fewer" }))

    await user.type(
      screen.getByRole("searchbox", { name: "Filter sources and services" }),
      "quote"
    )
    await waitFor(() =>
      expect(
        grid.queryByRole("link", { name: "Search" })
      ).not.toBeInTheDocument()
    )
    await user.clear(
      screen.getByRole("searchbox", { name: "Filter sources and services" })
    )
    await user.type(
      screen.getByRole("searchbox", { name: "Filter sources and services" }),
      "nothing"
    )
    expect(
      await screen.findByText("No source or service matches the filter.")
    ).toBeInTheDocument()
  })

  it("lists trace sources and says which have seen no services", async () => {
    explore("/traces")
    const grid = within(await screen.findByRole("grid", { name: "Sources" }))
    expect(await grid.findByRole("link", { name: "Tempo" })).toHaveAttribute(
      "href",
      "/traces/tempo"
    )
    expect(await grid.findByText("No services seen")).toBeInTheDocument()
    expect(await grid.findByRole("link", { name: "frontend" })).toHaveAttribute(
      "href",
      expect.stringContaining("service=frontend")
    )
  })

  it("lists metric sources without a services column", async () => {
    explore("/explore/metrics")
    const grid = within(await screen.findByRole("grid", { name: "Sources" }))
    expect(await grid.findByRole("link", { name: "Prom" })).toHaveAttribute(
      "href",
      "/explore/metrics/prom"
    )
    expect(grid.queryByText("Services")).not.toBeInTheDocument()
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument()
  })

  it.each([
    [appAdmin, true],
    [appViewer, false],
  ])(
    "points an Admin, and only an Admin, to add a missing source (%#)",
    async (principal, link) => {
      explore(
        "/explore/metrics",
        { "GET /datasources": pageOf("datasources", [loki]) },
        principal
      )
      expect(await screen.findByText("No metric sources")).toBeInTheDocument()
      expect(
        screen.queryByRole("link", { name: "Open datasources" }) !== null
      ).toBe(link)
    }
  )

  it("offers a retry when the sources cannot load", async () => {
    explore("/traces", {
      "GET /datasources": appProblem(500, "internal", "down"),
    })
    expect(
      await screen.findByText("Could not load the datasources")
    ).toBeInTheDocument()
  })
})

describe("explore entry addresses", () => {
  it.each([
    ["/logs?ds=es&q=error", "/logs/es", "error"],
    ["/traces?ds=jaeger", "/traces/jaeger", undefined],
    ["/logs?q=error", "/logs/loki", "error"],
    ["/traces?q=%7B%7D", "/traces/tempo", "{}"],
  ])("opens %s at %s", async (url, path, query) => {
    const { router } = explore(url)
    await screen.findByRole("main")
    await expect.poll(() => router.state.location.pathname).toBe(path)
    expect((router.state.location.search as { q?: string }).q).toBe(query)
  })

  it("opens the recently used source when the address carries a search", async () => {
    useSourceMemory.getState().remember("traces", "jaeger")
    const { router } = explore("/traces?q=x")
    await expect
      .poll(() => router.state.location.pathname)
      .toBe("/traces/jaeger")
  })

  it("stays on the list when no source fits", async () => {
    const { router } = explore("/explore/metrics?q=up", {
      "GET /datasources": pageOf("datasources", [loki]),
    })
    expect(await screen.findByText("No metric sources")).toBeInTheDocument()
    expect(router.state.location.pathname).toBe("/explore/metrics")
  })
})
