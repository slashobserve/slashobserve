import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"

import { addedTarget } from "./pin-capture"
import {
  latestPin,
  leadEvidence,
  pinDay,
  pinnedEntries,
  pinnedLabel,
  pinsOf,
} from "./pin-model"
import type { EvidenceItem } from "./claims-model"

type Pin = components["schemas"]["EvidencePin"]
type Cause = components["schemas"]["FindingCause"]

function pin(id: string, requestId: string, evidenceId: string): Pin {
  return {
    id,
    request_id: requestId,
    evidence_id: evidenceId,
    target: {
      kind: "dashboard",
      id: "d1",
      title: "Checkout overview",
      version: 4,
      block_id: null,
    },
    pinned_by: { id: "u1", name: "Priya" },
    pinned_at: "2026-12-02T15:10:00Z",
  }
}

function item(id: string, label: string): EvidenceItem {
  return {
    id,
    label,
    title: `${label} chart`,
    from: "now-1h",
    to: "now",
    own: false,
  }
}

const e1 = item("evidence-1", "E1")
const e2 = item("evidence-2", "E2")
const e6 = item("evidence-6", "E6")

function cause(panels: string[]): Cause {
  return {
    component: { kind: "service", name: "payments", namespace: null },
    kind: "dependency",
    mechanism: "gateway down",
    trigger: null,
    onset: null,
    affected: [],
    relation: "independent",
    knock_on_of: null,
    evidence: { panels, facts: [], trace_ids: [], queries: [] },
    estimate: null,
    confidence: null,
    band: null,
    stated: true,
    reads: null,
  }
}

describe("pinsOf and latestPin", () => {
  const pins = [
    pin("p1", "r1", "evidence-1"),
    pin("p2", "r2", "evidence-1"),
    pin("p3", "r1", "evidence-2"),
  ]

  it("keeps the pins of one answer, or of one evidence item in it", () => {
    expect(pinsOf(pins, "r1").map((p) => p.id)).toEqual(["p1", "p3"])
    expect(pinsOf(pins, "r1", "evidence-1").map((p) => p.id)).toEqual(["p1"])
  })

  it("takes the newest pin of an answer for its status line", () => {
    expect(latestPin(pins, "r1")?.id).toBe("p3")
    expect(latestPin(pins, "r9")).toBeNull()
  })
})

describe("pinnedLabel", () => {
  it("names the pinned item by its label, and says Evidence when the answer is not loaded", () => {
    const one = pin("p1", "r1", "evidence-2")
    expect(pinnedLabel(one, [e1, e2])).toBe("E2")
    expect(pinnedLabel(one, [])).toBe("Evidence")
  })
})

describe("pinDay", () => {
  it("writes the day and month, and the year only when it is another year", () => {
    const now = new Date("2026-12-03T10:00:00Z")
    expect(pinDay("2026-12-02T15:10:00Z", now, "UTC")).toBe("2 Dec")
    expect(pinDay("2025-11-14T15:10:00Z", now, "UTC")).toBe("14 Nov 2025")
  })
})

describe("leadEvidence", () => {
  it("offers the only item, or the first panel a cause cites, as the one to pin", () => {
    expect(leadEvidence({ causes: [] }, [e1])).toBe(e1)
    expect(
      leadEvidence({ causes: [cause(["evidence-6", "evidence-1"])] }, [
        e1,
        e2,
        e6,
      ])
    ).toBe(e6)
  })

  it("offers no single item when nothing picks one", () => {
    expect(leadEvidence({ causes: [] }, [e1, e2])).toBeNull()
    expect(
      leadEvidence({ causes: [cause(["evidence-9"])] }, [e1, e2])
    ).toBeNull()
  })
})

describe("pinnedEntries", () => {
  it("lists the newest pin first with its evidence item when the answer is loaded", () => {
    const entries = pinnedEntries(
      [pin("p1", "r1", "evidence-1"), pin("p2", "r2", "evidence-2")],
      (requestId) => (requestId === "r1" ? [e1, e2] : undefined)
    )
    expect(entries.map((entry) => [entry.pin.id, entry.item?.label])).toEqual([
      ["p2", undefined],
      ["p1", "E1"],
    ])
  })
})

describe("addedTarget", () => {
  it("reads the version a dashboard save made", () => {
    expect(
      addedTarget({
        key: ["dashboards", "d1", "saves"],
        variables: {},
        data: { kind: "saved", version: 5 },
      })
    ).toEqual({ kind: "dashboard", dashboardId: "d1", version: 5 })
  })

  it("ignores a save that became a proposal and other dashboard writes", () => {
    expect(
      addedTarget({
        key: ["dashboards", "d1", "saves"],
        variables: {},
        data: { kind: "proposed", proposalId: "x" },
      })
    ).toBeNull()
    expect(
      addedTarget({
        key: ["dashboards", "d1", "other"],
        variables: {},
        data: { kind: "saved", version: 5 },
      })
    ).toBeNull()
  })

  it("reads the panel block an observation write added, and ignores other blocks", () => {
    expect(
      addedTarget({
        key: undefined,
        variables: { observationId: "o1", kind: "panel", body: {} },
        data: { block: { id: "b1" } },
      })
    ).toEqual({ kind: "observation", observationId: "o1", blockId: "b1" })
    expect(
      addedTarget({
        key: undefined,
        variables: { observationId: "o1", kind: "text" },
        data: { block: { id: "b1" } },
      })
    ).toBeNull()
  })
})
