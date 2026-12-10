import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { testQueryClient } from "@/test/render"
import { fakeApi } from "@/test/signed-in"

import {
  answerIdOf,
  answerQuery,
  answerSavedActivityQuery,
  evidencePanels,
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

  it("lists the answers a dashboard saved from its finding.created activity", async () => {
    const api = fakeApi({
      "GET /activity": fixture(componentSchemas.ActivityList, {
        activity: [
          fixture(componentSchemas.ActivityEvent, {
            type: "finding.created",
            target: { kind: "finding", id: "row1" },
            data: { agent_request_id: "r1" },
          }),
          fixture(componentSchemas.ActivityEvent, {
            type: "finding.created",
            target: { kind: "finding", id: "row2" },
            data: {},
          }),
        ],
        next_cursor: null,
      }),
    })
    const read = await testQueryClient().query(answerSavedActivityQuery("d1"))
    expect(read).toEqual(["r1", "row2"])
    expect(api.requests.map((request) => request.search.toString())).toEqual([
      "dashboard_id=d1&type=finding.created&limit=50",
    ])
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
