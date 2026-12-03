import { describe, expect, it } from "vitest"

import {
  asOfText,
  datasourcesInScope,
  datasourcesText,
  draftOf,
  healthOf,
  healthyOfText,
  readAsOf,
  replayText,
  scopeInputOf,
  servicesText,
  signalWindowOf,
  toggled,
  unhealthyText,
  windowClock,
  windowLabel,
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
    { uid: "prom", name: "prom", health_state: "healthy" as const },
    { uid: "ch", name: "ch", health_state: "healthy" as const, slow: true },
    {
      uid: "loki",
      name: "loki",
      health_state: "failing" as const,
      failure_kind: "transient" as const,
    },
  ]

  it("counts the healthy datasources in scope, slow ones not among them", () => {
    expect(healthyOfText(datasourcesInScope(fresh, all))).toBe("1 of 3")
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

  it("names only the datasources that do not answer, not the slow ones", () => {
    expect(unhealthyText(all)).toBe("loki unreachable")
    expect(
      unhealthyText([
        ...all,
        {
          name: "es",
          health_state: "rechecking",
          failure_kind: "credentials",
        },
      ])
    ).toBe("loki unreachable · es failing")
    expect(unhealthyText(all.slice(0, 2))).toBeNull()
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
    expect(replayText(String(Date.UTC(2026, 10, 14, 9, 0)), "UTC")).toBe(
      "Replaying as of 14 Nov 09:00 UTC. Every query reads data up to that moment; nothing after it exists for this chat."
    )
  })
})

describe("the window pill", () => {
  const now = Date.UTC(2026, 11, 3, 21, 19)
  const utc = { ...fresh, timeZone: "UTC" }

  it("shows a window ending today as times only", () => {
    expect(windowLabel(utc)).toBe("Last 1h")
    expect(windowClock(utc, now)).toBe("20:19 to 21:19 UTC")
    expect(windowLabel({ ...utc, from: "now-15m" })).toBe("Last 15m")
  })

  it("adds the date when the window is not today", () => {
    const yesterday = {
      ...utc,
      from: String(Date.UTC(2026, 11, 2, 20, 19)),
      to: String(Date.UTC(2026, 11, 2, 21, 19)),
    }
    expect(windowLabel(yesterday)).toBeNull()
    expect(windowClock(yesterday, now)).toBe("2 Dec 20:19 to 21:19 UTC")
  })

  it("reads a replayed window back from its as-of time", () => {
    const replay = { ...utc, asOf: String(Date.UTC(2026, 10, 14, 9, 0)) }
    expect(windowLabel(replay)).toBe("As of 14 Nov 09:00")
    expect(windowClock(replay, now)).toBe("08:00 to 09:00 UTC")
  })

  it("names a relative window that does not end now", () => {
    expect(windowLabel({ ...utc, from: "now-1d/d", to: "now-1d/d" })).toBe(
      "Yesterday"
    )
  })
})

describe("toggled", () => {
  it("adds or removes one item", () => {
    expect(toggled(["a"], "b")).toEqual(["a", "b"])
    expect(toggled(["a", "b"], "a")).toEqual(["b"])
  })
})
