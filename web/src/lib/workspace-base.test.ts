import { describe, expect, it } from "vitest"

import {
  apiBaseOf,
  base,
  baseOf,
  leavesBase,
} from "./workspace-base"

describe("baseOf", () => {
  it("reads a workspace base from the first two segments", () => {
    expect(baseOf("/w/payments")).toBe("/w/payments")
    expect(baseOf("/w/payments/")).toBe("/w/payments")
    expect(baseOf("/w/payments/d/1/checkout")).toBe("/w/payments")
    expect(baseOf("/w/team-a2/api/v1")).toBe("/w/team-a2")
  })

  it("gives no base to a root path", () => {
    expect(baseOf("/")).toBe("")
    expect(baseOf("/d/1")).toBe("")
    expect(baseOf("/web/payments")).toBe("")
    expect(baseOf("/w")).toBe("")
    expect(baseOf("/w/")).toBe("")
  })

  it("gives no base to a slug the server would refuse", () => {
    expect(baseOf("/w/Payments/")).toBe("")
    expect(baseOf("/w/pay_ments/")).toBe("")
    expect(baseOf("/w/-payments/")).toBe("")
    expect(baseOf("/w/payments-/")).toBe("")
    expect(baseOf("/w/pay--ments/")).toBe("")
    expect(baseOf("/w/pay%2Fments/")).toBe("")
    expect(baseOf(`/w/${"a".repeat(63)}/`)).toBe(`/w/${"a".repeat(63)}`)
    expect(baseOf(`/w/${"a".repeat(64)}/`)).toBe("")
  })

  it("reads no base from the test page's address", () => {
    expect(base).toBe("")
  })
})

describe("apiBaseOf", () => {
  it("puts the API under the base", () => {
    expect(apiBaseOf("")).toBe("/api/v1")
    expect(apiBaseOf("/w/payments")).toBe("/w/payments/api/v1")
  })
})

describe("leavesBase", () => {
  it("is true only for a path under another workspace's base", () => {
    expect(leavesBase("/w/other/d/1", "/w/payments")).toBe(true)
    expect(leavesBase("/w/payments/", "")).toBe(true)
    expect(leavesBase("/w/payments/d/1", "/w/payments")).toBe(false)
    expect(leavesBase("/d/1", "/w/payments")).toBe(false)
    expect(leavesBase("/d/1", "")).toBe(false)
  })
})
