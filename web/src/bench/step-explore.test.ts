import { describe, expect, it } from "vitest"

import { stepExploreKind, stepExploreTarget } from "./step-explore"

const range = { from: "2026-12-02T14:49:00Z", to: "2026-12-02T15:49:00Z" }

describe("stepExploreKind", () => {
  it("maps each datasource type to its explorer", () => {
    expect(stepExploreKind("prometheus")).toBe("metrics")
    expect(stepExploreKind("loki")).toBe("logs")
    expect(stepExploreKind("clickhouse")).toBe("logs")
    expect(stepExploreKind("opensearch")).toBe("logs")
    expect(stepExploreKind("tempo")).toBe("traces")
    expect(stepExploreKind("jaeger")).toBe("traces")
    expect(stepExploreKind("mysql")).toBeNull()
  })
})

describe("stepExploreTarget", () => {
  it("opens the metrics page with the query and the run's window", () => {
    expect(
      stepExploreTarget(
        { datasource_uid: "prom", text: " sum(rate(x[1m])) " },
        "query_range",
        "prometheus",
        range
      )
    ).toEqual({
      to: "/explore/metrics/$datasourceUid",
      params: { datasourceUid: "prom" },
      search: { q: "sum(rate(x[1m]))", ...range },
    })
  })

  it("opens an instant query as a table", () => {
    expect(
      stepExploreTarget(
        { datasource_uid: "prom", text: "up" },
        "query_instant",
        "prometheus",
        { from: null, to: null }
      )?.search
    ).toEqual({ q: "up", mode: "table" })
  })

  it("opens logs and traces", () => {
    expect(
      stepExploreTarget(
        { datasource_uid: "loki", text: '{service="checkout"}' },
        "query_range",
        "loki",
        range
      )?.to
    ).toBe("/logs/$datasourceUid")
    expect(
      stepExploreTarget(
        { datasource_uid: "tempo", text: "{ status = error }" },
        "query_range",
        "tempo",
        range
      )?.to
    ).toBe("/traces/$datasourceUid")
  })

  it("offers nothing it cannot open", () => {
    expect(
      stepExploreTarget(
        { datasource_uid: "prom", text: 'rate(x{service="$service"}[1m])' },
        "query_range",
        "prometheus",
        range
      )
    ).toBeNull()
    expect(
      stepExploreTarget(
        { datasource_uid: "prom", text: "up" },
        "query_range",
        undefined,
        range
      )
    ).toBeNull()
    expect(
      stepExploreTarget(
        { datasource_uid: "x", text: "select 1" },
        "query_range",
        "mysql",
        range
      )
    ).toBeNull()
  })
})
