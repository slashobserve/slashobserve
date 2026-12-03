import { describe, expect, it, vi } from "vitest"
import * as z from "zod/mini"

import { parseJson, parsePayload, validItems } from "./parse"

const pair = z.object({ a: z.number() })

describe("parseJson", () => {
  it("returns the parsed value when it matches", () => {
    expect(parseJson(pair, '{"a":1,"b":2}', null)).toEqual({ a: 1 })
  })

  it.each([null, undefined, "", "{", '{"a":"1"}', "[]"])(
    "returns the fallback for %j",
    (text) => {
      expect(parseJson(pair, text, "fallback")).toBe("fallback")
    }
  )
})

describe("parsePayload", () => {
  const row = z.strictObject({ name: z.string() })
  const named = z.strictObject({ kind: z.literal("named"), name: z.string() })
  const counted = z.strictObject({ kind: z.literal("counted"), count: z.int() })
  const frame = z.object({
    rows: z.array(row),
    item: z.union([counted, named]),
    truncated: z.catch(z.boolean(), false),
  })

  it("drops members the schema does not declare, at any depth and inside a union", () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    const text = JSON.stringify({
      rows: [{ name: "a", added: 1 }],
      item: { kind: "named", name: "b", added: true },
    })
    expect(parsePayload(frame, text, null)).toEqual({
      rows: [{ name: "a" }],
      item: { kind: "named", name: "b" },
      truncated: false,
    })
    vi.restoreAllMocks()
  })

  it("refuses a wrong member even beside an undeclared one", () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    const text = JSON.stringify({
      rows: [{ name: 1, added: 1 }],
      item: { kind: "named", name: "b" },
    })
    expect(parsePayload(frame, text, "fallback")).toBe("fallback")
    vi.restoreAllMocks()
  })

  it.each([null, undefined, "{", "[]"])(
    "returns the fallback for %j",
    (text) => {
      expect(parsePayload(row, text, "fallback")).toBe("fallback")
    }
  )
})

describe("validItems", () => {
  it("keeps the items that match and drops the rest", () => {
    expect(
      z.parse(validItems(pair), [{ a: 1 }, { a: "x" }, null, { a: 2 }])
    ).toEqual([{ a: 1 }, { a: 2 }])
  })

  it("refuses a value that is not an array", () => {
    expect(z.safeParse(validItems(pair), { a: 1 }).success).toBe(false)
  })
})
