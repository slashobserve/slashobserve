import { describe, expect, it } from "vitest"

import {
  asOfText,
  datasourcesInScope,
  datasourcesText,
  draftOf,
  healthOf,
  healthyCountText,
  readAsOf,
  scopeInputOf,
  scopeLine,
  servicesText,
  signalWindowOf,
  toggled,
} from "./scope"

const fresh = draftOf(null, "Asia/Kolkata")

describe("draftOf and scopeInputOf", () => {
  it("starts a new scope on the last hour in the browser's zone", () => {
    expect(fresh).toEqual({
      from: "now-1h",
      to: "now",
      timeZone: "Asia/Kolkata",
      asOf: null,
      datasourceUids: [],
      services: [],
    })
    expect(scopeInputOf(fresh)).toEqual({
      from: "now-1h",
      to: "now",
      time_zone: "Asia/Kolkata",
    })
  })

  it("reads a saved scope, with no zone meaning UTC", () => {
    const draft = draftOf(
      {
        from: "now-6h",
        to: "now",
        time_zone: null,
        as_of: "1763090400000",
        datasource_uids: ["prom"],
        services: ["checkout"],
      },
      "Asia/Kolkata"
    )
    expect(draft.timeZone).toBe("UTC")
    expect(scopeInputOf(draft)).toEqual({
      from: "now-6h",
      to: "now",
      time_zone: "UTC",
      as_of: "1763090400000",
      datasource_uids: ["prom"],
      services: ["checkout"],
    })
  })
})

describe("signalWindowOf", () => {
  it("passes a window that ends now as a duration", () => {
    expect(signalWindowOf({ from: "now-1h", to: "now" })).toBe("1h")
    expect(signalWindowOf({ from: "now-15m", to: "now" })).toBe("15m")
    expect(signalWindowOf({ from: "now-1d/d", to: "now-1d/d" })).toBeUndefined()
    expect(signalWindowOf({ from: "1763090400000", to: "now" })).toBeUndefined()
  })
})

describe("healthOf", () => {
  it("says healthy, slow, unreachable or failing", () => {
    expect(healthOf({ health_state: "healthy" })).toEqual({
      word: "healthy",
      tone: "ok",
    })
    expect(healthOf({ health_state: "healthy", slow: true }).word).toBe("slow")
    expect(
      healthOf({ health_state: "failing", failure_kind: "transient" }).word
    ).toBe("unreachable")
    expect(
      healthOf({ health_state: "rechecking", failure_kind: "credentials" }).word
    ).toBe("failing")
    expect(healthOf({ health_state: "unchecked" }).tone).toBe("none")
  })
})

describe("the scope bar texts", () => {
  const all = [
    { uid: "prom", health_state: "healthy" as const },
    { uid: "ch", health_state: "healthy" as const, slow: true },
    { uid: "loki", health_state: "failing" as const },
  ]

  it("counts the healthy datasources in scope", () => {
    expect(healthyCountText(datasourcesInScope(fresh, all))).toBe(
      "1 of 3 healthy"
    )
    expect(
      datasourcesInScope({ datasourceUids: ["ch"] }, all).map((ds) => ds.uid)
    ).toEqual(["ch"])
  })

  it("names services and datasources briefly", () => {
    expect(servicesText([])).toBe("All services")
    expect(servicesText(["checkout"])).toBe("checkout")
    expect(servicesText(["checkout", "payments"])).toBe("checkout, payments")
    expect(servicesText(["checkout", "payments", "frontend"])).toBe(
      "checkout +2"
    )
    expect(datasourcesText(5, 5)).toBe("5 datasources")
    expect(datasourcesText(2, 5)).toBe("2 of 5 datasources")
  })

  it("folds the scope into one line for a phone", () => {
    expect(
      scopeLine({ ...fresh, services: ["checkout", "a", "b"] }, 5, 5)
    ).toBe("Last 1 hour · 5 datasources · checkout +2")
  })
})

describe("as of", () => {
  const now = Date.UTC(2026, 11, 3, 12, 0)

  it("reads a past time in the scope's zone", () => {
    expect(readAsOf("2026-11-14 09:00", "UTC", now)).toEqual({
      value: String(Date.UTC(2026, 10, 14, 9, 0)),
    })
    expect(readAsOf("now-1d", "UTC", now)).toHaveProperty("problem")
    expect(readAsOf("2027-01-01 00:00", "UTC", now)).toEqual({
      problem: "Pick a time in the past.",
    })
  })

  it("writes the replay time in the zone", () => {
    expect(asOfText(String(Date.UTC(2026, 10, 14, 9, 0)), "UTC")).toBe(
      "14 Nov 09:00 UTC"
    )
  })
})

describe("toggled", () => {
  it("adds or removes one item", () => {
    expect(toggled(["a"], "b")).toEqual(["a", "b"])
    expect(toggled(["a", "b"], "a")).toEqual(["b"])
  })
})
