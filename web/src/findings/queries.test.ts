import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { testQueryClient } from "@/test/render"
import { fakeApi, type SentRequest } from "@/test/signed-in"

import {
  evidencePanels,
  findingQuery,
  findingsForDashboardQuery,
} from "./queries"

const finding = (id: string) => fixture(componentSchemas.Finding, { id })

describe("finding queries", () => {
  it("reads one finding", async () => {
    fakeApi({
      "GET /findings/f1": fixture(componentSchemas.FindingEnvelope, {
        finding: finding("f1"),
      }),
    })
    const read = await testQueryClient().query(findingQuery("f1"))
    expect(read.finding.id).toBe("f1")
  })

  it("follows the cursor through every page of a dashboard's findings", async () => {
    const api = fakeApi({
      "GET /findings": ({ search }: SentRequest) =>
        search.get("cursor") === null
          ? { findings: [finding("f1")], next_cursor: "c2" }
          : { findings: [finding("f2")], next_cursor: null },
    })
    const read = await testQueryClient().query(findingsForDashboardQuery("d1"))
    expect(read.map((item) => item.id)).toEqual(["f1", "f2"])
    expect(api.requests.map((request) => request.search.toString())).toEqual([
      "dashboard_id=d1&limit=50",
      "dashboard_id=d1&limit=50&cursor=c2",
    ])
  })

  it("has no evidence panels without evidence", () => {
    expect(evidencePanels(finding("f1"))).toEqual([])
  })
})
