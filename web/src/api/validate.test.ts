import { afterEach, describe, expect, test, vi } from "vitest"
import * as z from "zod/mini"

import { api } from "./client"
import { ApiError, problemText, unwrap } from "./errors"
import { onlyUnknownMembers } from "@/lib/parse"

const baseUrl = "http://localhost/api/v1"

function reply(status: number, body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        new Response(
          body === undefined
            ? null
            : typeof body === "string"
              ? body
              : JSON.stringify(body),
          { status, headers: { "Content-Type": "application/json" } }
        )
      )
  )
}

async function failure(attempt: Promise<unknown>): Promise<ApiError> {
  const error: unknown = await attempt.then(
    () => undefined,
    (reason: unknown) => reason
  )
  expect(error).toBeInstanceOf(ApiError)
  return error as ApiError
}

describe("response validation", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  test("passes a response that matches the document", async () => {
    reply(200, { authenticated: false })
    const result = await api.GET("/auth/session", { baseUrl })
    expect(unwrap(result)).toEqual({ authenticated: false })
  })

  test("throws unexpected_response naming the route, never the data", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(200, { authenticated: "secret-value" })
    const error = await failure(api.GET("/auth/session", { baseUrl }))
    expect(error.code).toBe("unexpected_response")
    expect(error.status).toBe(200)
    expect(error.message).toBe("Unexpected response from GET /auth/session")
    expect(JSON.stringify(warn.mock.calls)).toContain("authenticated")
    expect(JSON.stringify(warn.mock.calls)).not.toContain("secret-value")
  })

  test("passes a member the document does not declare and reports it", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(200, { authenticated: false, extra: 1 })
    const result = await api.GET("/auth/session", { baseUrl })
    expect(unwrap(result)).toEqual({ authenticated: false, extra: 1 })
    expect(JSON.stringify(warn.mock.calls)).toContain("unrecognized_keys extra")
  })

  test("passes an undeclared member inside one member of a union", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    const body = { tables: [{ name: "logs", rows: 3 }], truncated: false }
    reply(200, body)
    const result = await api.GET("/datasources/{uid}/schema", {
      baseUrl,
      params: { path: { uid: "ch" } },
    })
    expect(unwrap(result)).toEqual(body)
  })

  test("refuses a wrong member even beside an undeclared one", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(200, { authenticated: "yes", extra: 1 })
    const error = await failure(api.GET("/auth/session", { baseUrl }))
    expect(error.code).toBe("unexpected_response")
  })

  test("parses a success body once, with or without a length", async () => {
    const text = JSON.stringify({ authenticated: false })
    for (const length of [undefined, String(text.length)]) {
      const headers = new Headers({ "Content-Type": "application/json" })
      if (length !== undefined) headers.set("Content-Length", length)
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValue(new Response(text, { status: 200, headers }))
      )
      const parse = vi.spyOn(JSON, "parse")
      const result = await api.GET("/auth/session", { baseUrl })
      expect(unwrap(result)).toEqual({ authenticated: false })
      expect(parse.mock.calls.filter(([arg]) => arg === text)).toHaveLength(1)
      parse.mockRestore()
    }
  })

  test("refuses a success status the operation does not document", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(200, { id: "x" })
    const error = await failure(
      api.POST("/service-accounts", {
        baseUrl,
        body: { name: "ci", role: "viewer" },
      })
    )
    expect(error.code).toBe("unexpected_response")
    expect(error.message).toBe(
      "Unexpected response from POST /service-accounts"
    )
  })

  test("refuses a body that is not JSON or is missing", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(200, "<html>")
    expect((await failure(api.GET("/auth/session", { baseUrl }))).code).toBe(
      "unexpected_response"
    )
    reply(200, "")
    expect((await failure(api.GET("/auth/session", { baseUrl }))).code).toBe(
      "unexpected_response"
    )
  })

  test("passes a documented response without a body", async () => {
    reply(204, undefined)
    const result = await api.POST("/auth/logout", { baseUrl })
    expect(result.response.status).toBe(204)
    const unwrapped: () => unknown = () => unwrap(result)
    expect(unwrapped()).toBeUndefined()
  })

  test("keeps the handling of an error body that matches the Error schema", async () => {
    reply(409, { error: "Name taken", code: "name_taken" })
    const result = await api.POST("/service-accounts", {
      baseUrl,
      body: { name: "ci", role: "viewer" },
    })
    const error = await failure(Promise.resolve().then(() => unwrap(result)))
    expect(error.status).toBe(409)
    expect(error.code).toBe("name_taken")
    expect(error.message).toBe("Name taken")
  })

  test("keeps the handling of an error body that does not match", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {})
    reply(500, { error: "Broke", code: "internal", trace: "t-1" })
    const result = await api.GET("/auth/session", { baseUrl })
    const error = await failure(Promise.resolve().then(() => unwrap(result)))
    expect(error.status).toBe(500)
    expect(error.code).toBe("internal")
    expect(warn).toHaveBeenCalledOnce()
    expect(JSON.stringify(warn.mock.calls)).not.toContain("t-1")
  })

  test("reads an error that is not JSON as before", async () => {
    reply(502, "Bad Gateway")
    const result = await api.GET("/auth/session", { baseUrl })
    const error = await failure(Promise.resolve().then(() => unwrap(result)))
    expect(error.code).toBe("unknown")
    expect(error.message).toBe("Request failed (502)")
  })

  test("gives unexpected_response a shared problem text", () => {
    const error = new ApiError(
      200,
      "unexpected_response",
      "Unexpected response"
    )
    expect(problemText(error)).toBe(
      "The server sent a response this page does not understand. Reload the page and try again."
    )
    expect(problemText(error, { codes: { unexpected_response: "Own" } })).toBe(
      "Own"
    )
  })
})

function issues(schema: z.ZodMiniType, value: unknown) {
  const result = z.safeParse(schema, value)
  if (result.success) throw new Error("expected a failure")
  return result.error.issues
}

const tables = z.strictObject({ tables: z.array(z.string()) })
const columns = z.strictObject({
  table: z.string(),
  columns: z.array(z.string()),
})

describe("onlyUnknownMembers", () => {
  test("accepts undeclared members at any depth", () => {
    const nested = z.strictObject({ inner: z.array(tables) })
    const value = { inner: [{ tables: [], added: 1 }], top: true }
    expect(onlyUnknownMembers(issues(nested, value))).toBe(true)
  })

  test("accepts a union when one member fails only on undeclared members", () => {
    const either = z.union([columns, tables])
    expect(onlyUnknownMembers(issues(either, { tables: [], added: 1 }))).toBe(
      true
    )
  })

  test("refuses any other problem", () => {
    const either = z.union([columns, tables])
    expect(onlyUnknownMembers(issues(tables, { tables: "x", added: 1 }))).toBe(
      false
    )
    expect(onlyUnknownMembers(issues(tables, {}))).toBe(false)
    expect(onlyUnknownMembers(issues(either, { tables: [1], added: 1 }))).toBe(
      false
    )
  })
})
