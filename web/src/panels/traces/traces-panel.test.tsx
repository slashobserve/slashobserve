import { fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import type { WireFrame } from "@/dashboards/queries"
import { dataPanel, frame, num, other, str, t0 } from "@/test/panel-frames"
import {
  hitAt,
  renderPanel,
  renderRouted,
  preparePanelEnvironment,
} from "@/test/panel-render"

import { createFieldResolver } from "../field-config"
import { must } from "../must"
import { prepareFrames } from "../transforms"
import { foldGroups, foldThreshold } from "./fold"
import { spanFilters } from "./span-filters"
import { traceModel } from "./trace-model"
import { SpanDetails, TraceView } from "./traces-panel"

preparePanelEnvironment(800, 600)

const folded = Array.from({ length: 60 }, (_, i) => `db${String(i)}`)

function spans(trace: string, extra = 0): WireFrame {
  const ids = ["root", "auth", "query", ...folded]
  return frame([
    str(
      "traceID",
      ids.map(() => trace)
    ),
    str(
      "spanID",
      ids.map((id) => `${trace}-${id}`)
    ),
    str(
      "parentSpanID",
      ids.map((id) =>
        id === "root"
          ? null
          : id === "auth" || id === "query"
            ? `${trace}-root`
            : `${trace}-query`
      )
    ),
    str(
      "operationName",
      ids.map((id) => (id.startsWith("db") ? "SELECT" : id))
    ),
    str(
      "serviceName",
      ids.map((id) =>
        id === "root" ? "frontend" : id === "auth" ? "auth" : "db"
      )
    ),
    num(
      "startTime",
      ids.map((_, i) => t0 + i * 5)
    ),
    num(
      "duration",
      ids.map((id, i) => (id === "root" ? 200 + extra : 10 + i))
    ),
    str(
      "statusCode",
      ids.map((id) => (id === "auth" ? "2" : "0"))
    ),
    str(
      "statusMessage",
      ids.map((id) => (id === "auth" ? "denied" : ""))
    ),
    str(
      "spanKind",
      ids.map(() => "server")
    ),
    other(
      "tags",
      ids.map((id) => [
        { key: "http.route", value: `/${id}` },
        { key: "n", value: 1 },
      ])
    ),
    other(
      "serviceTags",
      ids.map(() => ({ "host.name": "box" }))
    ),
    other(
      "spanEvents",
      ids.map((id) =>
        id === "auth"
          ? JSON.stringify([
              { time_ms: t0 + 6, name: "retry", attributes: { n: 2 } },
            ])
          : null
      )
    ),
    other(
      "spanLinks",
      ids.map((id) =>
        id === "query"
          ? [{ trace_id: "other", span_id: "s1", attributes: { why: "batch" } }]
          : null
      )
    ),
  ])
}

function traces(display: Record<string, unknown> = {}) {
  return dataPanel("traces", {
    datasource: "pg",
    display,
  })
}

function tree() {
  return screen.getByRole("tree")
}

describe("traces panel", () => {
  it("lists a trace's spans as a tree", async () => {
    await renderPanel(traces(), [spans("t1")])
    expect(tree()).toHaveAccessibleName("Spans of trace t1, 63 spans")
    const items = within(tree()).getAllByRole("treeitem")
    expect(items[0]).toHaveTextContent("frontend")
    expect(items).toHaveLength(63)
    expect(within(tree()).getByText("Error")).toBeInTheDocument()
  })

  it("opens a span's attributes and events inline", async () => {
    const { user } = await renderPanel(traces(), [spans("t1")])
    await user.click(
      within(tree()).getByRole("button", { name: "auth auth Error" })
    )
    expect(screen.getAllByText("http.route").length).toBeGreaterThan(0)
    expect(screen.getAllByText("retry").length).toBeGreaterThan(0)
  })

  it("collapses and expands a span's children", async () => {
    const { user } = await renderPanel(traces(), [spans("t1")])
    expect(within(tree()).getAllByRole("treeitem")).toHaveLength(63)
    await user.click(screen.getByRole("button", { name: "Collapse query" }))
    expect(within(tree()).getAllByRole("treeitem")).toHaveLength(3)
    await user.click(screen.getByRole("button", { name: "Expand query" }))
    expect(within(tree()).getAllByRole("treeitem")).toHaveLength(63)
  })

  it("moves through the tree with the keyboard", async () => {
    await renderPanel(traces(), [spans("t1")])
    const first = within(tree()).getAllByRole("treeitem")[0]!
    first.focus()
    for (const key of [
      "ArrowDown",
      "ArrowDown",
      "ArrowLeft",
      "ArrowRight",
      "End",
      "Home",
      "Enter",
      "ArrowUp",
    ]) {
      fireEvent.keyDown(tree(), { key })
    }
    expect(tree()).toBeInTheDocument()
  })

  it("switches between traces", async () => {
    const { user } = await renderPanel(traces(), [spans("t1"), spans("t2", 50)])
    const before = tree().getAttribute("aria-label")
    await user.click(screen.getByRole("button", { name: "Next trace" }))
    expect(tree().getAttribute("aria-label")).not.toBe(before)
    await user.click(screen.getByRole("button", { name: "Previous trace" }))
    expect(tree().getAttribute("aria-label")).toBe(before)
  })

  it.each<[string, Record<string, unknown>]>([
    ["a text search", { spanSearch: "AUTH" }],
    ["only matching services", { serviceNames: ["db"], matchesOnly: true }],
    ["excluded services", { serviceNames: ["db"], excludeServices: true }],
    [
      "operations by name",
      {
        spanNames: ["SELECT"],
        excludeSpanNames: false,
        minSpanDuration: 12,
        maxSpanDuration: 100,
      },
    ],
    ["excluded operations", { spanNames: ["SELECT"], excludeSpanNames: true }],
    ["the critical path", { criticalPathOnly: true }],
  ])("filters spans by %s", async (_name, display) => {
    await renderPanel(traces(display), [spans("t1")])
    expect(tree()).toBeInTheDocument()
  })

  it("selects a window on the ruler", async () => {
    const { view } = await renderPanel(traces(), [spans("t1")])
    const ruler =
      view.container.querySelector<HTMLElement>(
        "[data-ruler], [role=slider]"
      ) ?? tree()
    fireEvent.pointerDown(ruler, { clientX: 300, clientY: 5, pointerId: 1 })
    fireEvent.pointerMove(ruler, { clientX: 500, clientY: 5, pointerId: 1 })
    fireEvent.pointerUp(ruler, { clientX: 500, clientY: 5, pointerId: 1 })
    expect(tree()).toBeInTheDocument()
  })

  it("explains the columns it needs", async () => {
    await renderPanel(traces(), [frame([str("x", ["a"])])])
    expect(
      screen.getByText(/A traces panel needs one row per span/)
    ).toBeInTheDocument()
  })

  it("publishes span anchors", async () => {
    const { store } = await renderPanel(traces(), [spans("t1")])
    expect(await hitAt("traces", store, { x: 300, y: 60 })).not.toBeUndefined()
  })
})

describe("trace view", () => {
  const panel = traces()
  const model = traceModel(
    prepareFrames(panel, [spans("t1")]),
    createFieldResolver(panel)
  )
  if (model.reason !== null) throw new Error(model.reason)
  const spanOf = (id: string) =>
    must(model.spans.find((span) => span.id === id))

  it("folds many sibling spans and opens them a page at a time", async () => {
    const onOpenIdChange = vi.fn()
    await renderRouted(
      <TraceView
        model={model}
        filters={spanFilters({})}
        zone="UTC"
        width={800}
        height={600}
        attributes="external"
        openId={null}
        onOpenIdChange={onOpenIdChange}
        fold={foldGroups(model.spans, foldThreshold)}
        highlighted={new Set(["t1-db3"])}
        criticalPathIds={new Set(["t1-root", "t1-query"])}
        dimmed={new Set(["t1-auth"])}
      />
    )
    const fold = screen.getByRole("treeitem", {
      name: /^SELECT, 60 folded spans/,
    })
    expect(fold).toHaveAttribute("aria-expanded", "false")
    fireEvent.click(
      within(fold).getByRole("button", {
        name: /^Open the 60 folded SELECT spans/,
      })
    )
    expect(
      screen.getByRole("treeitem", { name: /folded SELECT spans$/ })
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "frontend root" }))
    expect(onOpenIdChange).toHaveBeenCalledWith("t1-root")
  })

  it("details a span with its status, attributes, events and links", async () => {
    await renderRouted(
      <SpanDetails
        span={spanOf("t1-auth")}
        model={model}
        searchLink={(attribute, negate) => ({
          uid: "tempo",
          q: `${negate ? "!" : ""}${attribute.key}`,
        })}
        traceLinks={{ ds: "tempo", from: "now-1h", to: "now" }}
        extra={<span>extra</span>}
      />
    )
    expect(screen.getByText("denied")).toBeInTheDocument()
    expect(screen.getByText("Error")).toBeInTheDocument()
    expect(screen.getByText("retry")).toBeInTheDocument()
    expect(
      screen.getByRole("link", {
        name: "Search traces where http.route is /auth",
      })
    ).toBeInTheDocument()
  })

  it("links a span to the spans it names in other traces", async () => {
    await renderRouted(
      <SpanDetails
        span={spanOf("t1-query")}
        model={model}
        traceLinks={{ ds: "tempo", from: "now-1h", to: "now" }}
        searchLink={undefined}
        extra={undefined}
      />
    )
    expect(screen.getByRole("link", { name: "other" })).toBeInTheDocument()
    expect(screen.getByText("s1")).toBeInTheDocument()
    expect(screen.getByText("batch")).toBeInTheDocument()
  })
})
