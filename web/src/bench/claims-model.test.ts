import { describe, expect, it } from "vitest"

import {
  checkedText,
  claimEvidenceLabel,
  datasourceNames,
  evidenceItems,
  notCheckedText,
  refusedText,
  strengthText,
} from "./claims-model"

const names = new Map([
  ["prom-uid", "prom"],
  ["loki-uid", "loki"],
])

describe("evidenceItems", () => {
  it("numbers the evidence and takes each panel's own window", () => {
    const items = evidenceItems({
      from: "2026-12-03T14:49:00Z",
      to: "2026-12-03T15:49:00Z",
      evidence: [
        { id: "evidence-1", title: "Checkout 5xx per minute" },
        { id: "evidence-2", title: "" },
      ],
      evidence_windows: [
        {
          panel_id: "evidence-2",
          from: "2026-12-02T14:49:00Z",
          to: "2026-12-02T15:49:00Z",
          own: true,
        },
      ],
    })
    expect(items).toEqual([
      {
        id: "evidence-1",
        label: "E1",
        title: "Checkout 5xx per minute",
        from: "2026-12-03T14:49:00Z",
        to: "2026-12-03T15:49:00Z",
        own: false,
      },
      {
        id: "evidence-2",
        label: "E2",
        title: "Evidence 2",
        from: "2026-12-02T14:49:00Z",
        to: "2026-12-02T15:49:00Z",
        own: true,
      },
    ])
    expect(claimEvidenceLabel("evidence-2", items)).toBe("E2")
    expect(claimEvidenceLabel("evidence-9", items)).toBe("evidence-9")
  })
})

describe("coverage texts", () => {
  it("names what was checked and why the rest was not", () => {
    expect(checkedText(["prom-uid", "gone"], names)).toBe("prom, gone")
    expect(
      notCheckedText(
        {
          name: "loki-uid",
          datasource: "loki-uid",
          reason: "unreachable",
          note: null,
        },
        names
      )
    ).toBe("loki (unreachable)")
    expect(
      notCheckedText(
        {
          name: "per-request causality",
          datasource: null,
          reason: "not_a_source",
          note: "no request ids in the spans",
        },
        names
      )
    ).toBe(
      "per-request causality (holds nothing about this: no request ids in the spans)"
    )
  })

  it("names datasources as the server named them for the reader", () => {
    const read = datasourceNames(
      {
        checked_datasources: [
          { uid: "prom-uid", name: "Prometheus" },
          { uid: "ch-uid", name: "ClickHouse" },
          { uid: "hidden-uid", name: null },
        ],
        not_checked: [
          {
            name: "loki-uid",
            datasource: "loki-uid",
            datasource_name: "Loki",
            reason: "unreachable",
            note: null,
          },
        ],
      },
      names
    )
    expect(checkedText(["prom-uid", "ch-uid", "hidden-uid"], read)).toBe(
      "Prometheus, ClickHouse, hidden-uid"
    )
    expect(read.get("loki-uid")).toBe("Loki")
    expect(datasourceNames({}, names).get("prom-uid")).toBe("prom")
  })

  it("says when reads were refused and how strong a cause is", () => {
    expect(refusedText(0)).toBeNull()
    expect(refusedText(2)).toBe(
      "2 reads were refused at the call limit, so counts may be partial."
    )
    expect(strengthText({ strength: 3, confidence: "high" })).toBe(
      "Confirmed by 3 reads"
    )
    expect(strengthText({ strength: null, confidence: null })).toBeNull()
  })
})
