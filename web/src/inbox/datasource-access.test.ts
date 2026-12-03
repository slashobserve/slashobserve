import { describe, expect, test } from "vitest"

import { ApiError } from "@/api/errors"

import { decidedText, decisionText } from "./datasource-access"

describe("decisionText", () => {
  test("a grant says everyone can read the datasource now", () => {
    expect(decisionText("grant", "Audit log")).toBe(
      "Everyone can read Audit log now."
    )
    expect(decisionText("decline", "Audit log")).toBe(
      "Declined. Audit log stays readable by Admins only."
    )
  })
})

describe("decidedText", () => {
  test("a request someone else decided says so", () => {
    expect(
      decidedText(new ApiError(409, "request_decided", "already granted"))
    ).toBe("Someone already decided this request.")
    expect(
      decidedText(new ApiError(409, "datasource_changed", "changed"))
    ).toBe("changed")
    expect(decidedText(new Error("network"))).toBe(
      "The decision was not saved."
    )
  })
})
