import { describe, expect, test } from "vitest"

import { ApiError } from "@/api/errors"

import { askedDatasource, reasonProblem, sentOf } from "./ask-admin"

const noAccess = (datasource: string | null) => ({
  name: datasource ?? "payments",
  datasource,
  reason: "no_access" as const,
  note: null,
})

describe("askedDatasource", () => {
  test("takes the step's own datasource first", () => {
    expect(
      askedDatasource(
        {
          query: {
            datasource_uid: "audit",
            datasource_name: "Audit",
            text: "up",
            rows: 0,
            series: 0,
            points: 0,
            empty: true,
          },
        },
        [noAccess("other")]
      )
    ).toBe("audit")
  })

  test("falls back to the one datasource the answer could not read", () => {
    expect(askedDatasource({}, [noAccess("audit")])).toBe("audit")
    expect(askedDatasource({}, [noAccess("a"), noAccess("b")])).toBeNull()
    expect(askedDatasource({}, [noAccess(null)])).toBeNull()
  })
})

describe("reasonProblem", () => {
  test("keeps the reason to one short line", () => {
    expect(reasonProblem("for the incident")).toBeNull()
    expect(reasonProblem("two\nlines")).not.toBeNull()
    expect(reasonProblem("x".repeat(201))).not.toBeNull()
  })
})

describe("sentOf", () => {
  test("an open request reads as sent and a readable datasource as readable", () => {
    expect(sentOf(new ApiError(409, "request_open", "open"))).toBe("sent")
    expect(sentOf(new ApiError(409, "already_readable", "can read"))).toBe(
      "readable"
    )
    expect(sentOf(new ApiError(500, "internal", "boom"))).toBeNull()
    expect(sentOf(new Error("network"))).toBeNull()
  })
})
