import type { ReactNode } from "react"
import { QueryClientProvider } from "@tanstack/react-query"
import { act, renderHook, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { testQueryClient } from "@/test/render"
import { fakeApi, problem, type SentRequest } from "@/test/signed-in"

import {
  answerIdOf,
  answerQuery,
  evidencePanels,
  useDashboardAnswers,
} from "./queries"

const answer = (id: string) => fixture(componentSchemas.Finding, { id })

describe("answer queries", () => {
  it("reads one answer by the id of its run", async () => {
    fakeApi({
      "GET /observe/r1/answer": fixture(componentSchemas.FindingEnvelope, {
        finding: answer("r1"),
      }),
    })
    const read = await testQueryClient().query(answerQuery("r1"))
    expect(read.finding.id).toBe("r1")
  })

  describe("a dashboard's saved answers", () => {
    const row = (id: string, runId: string | null) =>
      fixture(componentSchemas.ActivityEvent, {
        type: "finding.created",
        target: { kind: "finding", id },
        data: runId === null ? {} : { agent_request_id: runId },
      })
    const envelope = (id: string) =>
      fixture(componentSchemas.FindingEnvelope, { finding: answer(id) })

    function hook() {
      const queryClient = testQueryClient()
      return renderHook(() => useDashboardAnswers("d1"), {
        wrapper: ({ children }: { children: ReactNode }) => (
          <QueryClientProvider client={queryClient}>
            {children}
          </QueryClientProvider>
        ),
      })
    }

    it("fetches an answer for each row shown and pages on by the cursor", async () => {
      const api = fakeApi({
        "GET /activity": ({ search }: SentRequest) =>
          search.get("cursor") === null
            ? { activity: [row("row1", "r1")], next_cursor: "c2" }
            : { activity: [row("row2", null)], next_cursor: null },
        "GET /observe/r1/answer": envelope("r1"),
        "GET /observe/row2/answer": envelope("row2"),
      })
      const { result } = hook()
      await waitFor(() =>
        expect(result.current.answers?.map((item) => item.id)).toEqual(["r1"])
      )
      expect(result.current.older.available).toBe(true)
      expect(api.sent("GET", "/observe/row2/answer")).toHaveLength(0)

      act(() => result.current.older.onLoad())
      await waitFor(() =>
        expect(result.current.answers?.map((item) => item.id)).toEqual([
          "r1",
          "row2",
        ])
      )
      expect(result.current.older.available).toBe(false)
      expect(api.requests.map((request) => request.search.toString())).toContain(
        "dashboard_id=d1&type=finding.created&limit=50&cursor=c2"
      )
    })

    it("skips a row whose answer is hidden or deleted", async () => {
      fakeApi({
        "GET /activity": {
          activity: [row("row1", "r1"), row("row2", "r2")],
          next_cursor: null,
        },
        "GET /observe/r1/answer": problem(404, "not_found"),
        "GET /observe/r2/answer": envelope("r2"),
      })
      const { result } = hook()
      await waitFor(() =>
        expect(result.current.answers?.map((item) => item.id)).toEqual(["r2"])
      )
    })

    it("reports a page that failed to load", async () => {
      let calls = 0
      fakeApi({
        "GET /activity": () =>
          ++calls === 1
            ? { activity: [], next_cursor: "c2" }
            : problem(500, "internal", "Server broke"),
      })
      const { result } = hook()
      await waitFor(() => expect(result.current.older.available).toBe(true))
      act(() => result.current.older.onLoad())
      await waitFor(() =>
        expect(result.current.older.error).toBe("Server broke")
      )
    })
  })

  it("names an answer by its run, or by the finding row when it has no run", () => {
    const event = (data: Record<string, unknown>) =>
      fixture(componentSchemas.ActivityEvent, {
        target: { kind: "finding", id: "row1" },
        data,
      })
    expect(answerIdOf(event({ agent_request_id: "r1" }))).toBe("r1")
    expect(answerIdOf(event({ agent_request_id: "" }))).toBe("row1")
    expect(answerIdOf(event({}))).toBe("row1")
  })

  it("has no evidence panels without evidence", () => {
    expect(evidencePanels(answer("f1"))).toEqual([])
  })
})
