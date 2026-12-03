import { describe, expect, it } from "vitest"

import {
  askLink,
  buildPath,
  chatPath,
  dashboardLink,
  dashboardPath,
  findingPath,
  folderPath,
  logsLink,
  logsPath,
  logsUrl,
  observationLink,
  observationPath,
  observationsLink,
  proposalLink,
  proposalPath,
  slugOf,
  traceLink,
  tracesLink,
  tracesPath,
  traceUrl,
  traceUrlTemplate,
} from "./links"

describe("slugOf", () => {
  it.each([
    ["Checkout health", "checkout-health"],
    ["Thanos / Query -- p99 (5m)", "thanos-query-p99-5m"],
    ["  --Shop!--  ", "shop"],
    ["K8s 1.30 nodes", "k8s-1-30-nodes"],
    ["Café Über ops", "caf-ber-ops"],
    ["監視ダッシュボード", ""],
    ["İstanbul", "stanbul"],
    ["Kube", "ube"],
    ["🔥 Errors 🔥", "errors"],
    ["", ""],
    ["!!! ---", ""],
    ["Versions", ""],
    ["Versions v2", "versions-v2"],
    ["a".repeat(70), "a".repeat(60)],
    ["a".repeat(59) + " bcd", "a".repeat(59)],
  ])("slugs %j as %j", (title, slug) => {
    expect(slugOf(title)).toBe(slug)
  })
})

describe("dashboard addresses", () => {
  const id = "0b6f9c1e-7a52-4c1b-9d3e-2f8a6b4c5d10"

  it.each([
    ["with a title", "Checkout health", `/d/${id}/checkout-health`],
    ["without a title", undefined, `/d/${id}`],
    ["whose title has no slug", "監視", `/d/${id}`],
  ])("builds the path %s", (_, title, path) => {
    expect(dashboardPath(id, title)).toBe(path)
  })

  it("escapes the id", () => {
    expect(dashboardPath("a/b")).toBe("/d/a%2Fb")
  })

  it("gives the router the slug only when the title has one", () => {
    expect(dashboardLink(id, "Shop").params).toEqual({
      dashboardId: id,
      slug: "shop",
    })
    expect(dashboardLink(id, "!!!").params.slug).toBeUndefined()
    expect(dashboardLink(id).params.slug).toBeUndefined()
  })

  it("builds the folder, chat and build paths", () => {
    expect(folderPath(id)).toBe(`/f/${id}`)
    expect(chatPath(id)).toBe(`/c/${id}`)
    expect(buildPath(id)).toBe(`/b/${id}`)
  })

  it("builds the finding address", () => {
    expect(findingPath(id)).toBe(`/findings/${id}`)
  })
})

describe("observation addresses", () => {
  const id = "5d1c3e0a-2f64-4b7e-8a19-3c6d7e8f9a01"

  it("builds the observation path and escapes the id", () => {
    expect(observationPath(id)).toBe(`/o/${id}`)
    expect(observationPath("a/b")).toBe("/o/a%2Fb")
  })

  it("gives the router the observation id", () => {
    expect(observationLink(id)).toEqual({
      to: "/o/$observationId",
      params: { observationId: id },
    })
  })

  it("builds the list address with or without the new panel", () => {
    expect(observationsLink()).toEqual({ to: "/observations", search: {} })
    expect(observationsLink({ new: "1" })).toEqual({
      to: "/observations",
      search: { new: "1" },
    })
  })
})

describe("logs and trace addresses", () => {
  const traceId = "4bf92f3577b34da6a3ce929d0e0e4736"

  it("builds a trace address with only the datasource", () => {
    expect(traceUrl(traceId, "tempo")).toBe(`/t/${traceId}?ds=tempo`)
  })

  it("appends the range after the datasource", () => {
    expect(traceUrl(traceId, "ch", { from: "1760000000000", to: "now" })).toBe(
      `/t/${traceId}?ds=ch&from=1760000000000&to=now`
    )
  })

  it("gives the router the trace id and search", () => {
    expect(traceLink(traceId, "tempo")).toEqual({
      to: "/t/$traceId",
      params: { traceId },
      search: { ds: "tempo", from: undefined, to: undefined, span: undefined },
    })
  })

  it("carries the observation the person came from to the trace", () => {
    const observation = "8b1f6c1e-3f5a-4c2e-9a77-0c1d2e3f4a5b"
    expect(
      traceLink(traceId, "tempo", undefined, undefined, observation).search
        .observation
    ).toBe(observation)
    expect(
      traceUrl(traceId, "ch", { from: "1", to: "now" }, undefined, observation)
    ).toBe(`/t/${traceId}?ds=ch&from=1&to=now&observation=${observation}`)
  })

  it("adds the span after the range", () => {
    const span = "7f3a9c12e4b0d5a1"
    expect(traceUrl(traceId, "ch", { from: "1", to: "now" }, span)).toBe(
      `/t/${traceId}?ds=ch&from=1&to=now&span=${span}`
    )
    expect(traceLink(traceId, "tempo", undefined, span).search.span).toBe(span)
  })

  it("percent-encodes the logs query", () => {
    expect(
      logsUrl("loki", {
        q: '{service_name="checkout"}',
        from: "now-1h",
        to: "now",
      })
    ).toBe(
      "/logs/loki?q=%7Bservice_name%3D%22checkout%22%7D&from=now-1h&to=now"
    )
  })

  it("escapes the datasource uid in the logs path", () => {
    expect(logsUrl("a/b")).toBe("/logs/a%2Fb")
    expect(logsPath("a/b")).toBe("/logs/a%2Fb")
    expect(tracesPath("a/b")).toBe("/traces/a%2Fb")
  })

  it("gives the router the source page and its uid", () => {
    expect(logsLink("loki", { q: "a" })).toEqual({
      to: "/logs/$datasourceUid",
      params: { datasourceUid: "loki" },
      search: { q: "a" },
    })
    expect(tracesLink("tempo")).toEqual({
      to: "/traces/$datasourceUid",
      params: { datasourceUid: "tempo" },
      search: {},
    })
  })
})

describe("proposal addresses", () => {
  const id = "9a7b6c5d-4e3f-4a2b-8c1d-0e9f8a7b6c5d"

  it("builds the proposal path and escapes the id", () => {
    expect(proposalPath(id)).toBe(`/proposals/${id}`)
    expect(proposalPath("a/b")).toBe("/proposals/a%2Fb")
  })

  it("gives the router the proposal id", () => {
    expect(proposalLink(id)).toEqual({
      to: "/proposals/$proposalId",
      params: { proposalId: id },
    })
  })
})

describe("askLink", () => {
  it("opens the Ask page with the prompt filled in", () => {
    expect(askLink("why is checkout slow")).toEqual({
      to: "/ask",
      search: { prompt: "why is checkout slow" },
    })
  })

  it("names the dashboard the prompt revises", () => {
    expect(askLink("add a row", "d1")).toEqual({
      to: "/ask",
      search: { prompt: "add a row", dashboard: "d1" },
    })
  })

  it("names the kind to pick in the box", () => {
    expect(askLink("add a row", "d1", "revise")).toEqual({
      to: "/ask",
      search: { prompt: "add a row", dashboard: "d1", kind: "revise" },
    })
  })
})

describe("traceUrlTemplate", () => {
  it("leaves the trace id and the range to the link's own tokens", () => {
    expect(traceUrlTemplate("tempo 1")).toBe(
      "/t/${__value.traceId}?ds=tempo+1&from=${__from}&to=${__to}"
    )
  })
})
