import { describe, expect, test } from "bun:test"
import { issueFacts } from "../src/grounding/facts"
import { type GroundingRecord, newRecord } from "../src/grounding/record"
import {
  isStoredRecord,
  packRecord,
  unpackRecord,
} from "../src/grounding/stored"

const query =
  'histogram_quantile(0.95, sum by (le, service_name, http_route) (rate(http_server_request_duration_seconds_bucket{service_name=~"checkout|cart|payment", http_route!=""}[5m])))'

function busyRecord(): GroundingRecord {
  const r = newRecord("enforce")
  if (r === undefined) {
    throw new Error("enforce makes a record")
  }
  for (let read = 0; read < 10; read++) {
    const values = Array.from({ length: 120 }, (_, i) => ({
      value: 0.1 + i * 0.013 + read,
      seconds_after_from: i * 60,
      labels: {
        service_name: `svc-${String(i % 4)}`,
        http_route: `/api/route/${String(i % 4)}`,
      },
    }))
    issueFacts(
      r,
      "measure_window",
      JSON.stringify({ query: `${query} offset ${String(read)}m` }),
      JSON.stringify({ query, values }),
      []
    )
  }
  return r
}

const bytes = (value: unknown) =>
  new TextEncoder().encode(JSON.stringify(value)).length

describe("the stored grounding record", () => {
  test("comes back exactly as it was stored", () => {
    const r = busyRecord()
    expect(r.facts.length).toBe(400)
    const stored: unknown = JSON.parse(JSON.stringify(packRecord(r)))
    if (!isStoredRecord(stored)) {
      throw new Error("a packed record is a stored record")
    }
    expect(unpackRecord(stored)).toEqual(r)
  })

  test("keeps each query once, so a busy run stays far under the cap", () => {
    const r = busyRecord()
    expect(bytes(r)).toBeGreaterThan(200_000)
    expect(bytes(packRecord(r))).toBeLessThan(100_000)
  })
})
