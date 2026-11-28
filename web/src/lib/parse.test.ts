import { describe, expect, it } from "vitest"
import * as z from "zod/mini"

import { parseJson, validItems } from "./parse"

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
