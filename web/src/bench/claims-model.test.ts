import { describe, expect, it } from "vitest"

import type { components } from "@/api/schema.gen"

import {
  captionWindow,
  causeRow,
  checkedText,
  claimEvidenceLabel,
  datasourceNames,
  evidenceItems,
  evidenceNumeral,
  leadItem,
  leadMoment,
  leadSentence,
  momentText,
  notCheckedLine,
  notCheckedText,
  refusedText,
  ruledOutItems,
  startsWithText,
  strengthDetail,
  strengthText,
  textParts,
} from "./claims-model"

type Cause = components["schemas"]["FindingCause"]

function cause(overrides: Partial<Cause> = {}): Cause {
  return {
    component: { kind: "service", name: "checkout", namespace: null },
    kind: "deploy",
    mechanism: "Retries exhausted the connection pool.",
    trigger: { kind: "deploy", key: "2.14.0", value: null },
    onset: "2026-12-03T15:11:00Z",
    affected: [],
    relation: "independent",
    knock_on_of: null,
    evidence: { panels: ["evidence-2"], facts: [], trace_ids: [], queries: [] },
    estimate: null,
    confidence: null,
    band: null,
    stated: true,
    ...overrides,
  }
}

const claim = {
  text: "Checkout 5xx rose from 11/min to 37/min.",
  figures: [{ text: "37/min", value: 37, unit: "/min", quantity: null }],
  evidence: ["evidence-1"],
  inferred: false,
}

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

describe("the answer's parts", () => {
  it("bolds figures and shows identifiers as code", () => {
    expect(textParts("pool_size hit 37/min at `20:41`", ["37/min"])).toEqual([
      { kind: "code", text: "pool_size" },
      { kind: "text", text: " hit " },
      { kind: "figure", text: "37/min" },
      { kind: "text", text: " at " },
      { kind: "code", text: "20:41" },
    ])
    expect(textParts("rose 38% in 2 min", [], true)).toEqual([
      { kind: "text", text: "rose " },
      { kind: "figure", text: "38%" },
      { kind: "text", text: " in " },
      { kind: "figure", text: "2" },
      { kind: "text", text: " min" },
    ])
  })

  it("leads with the answer's first line unless a claim repeats it", () => {
    const markdown = "## **Checkout broke after the deploy.**\n\nMore."
    expect(leadSentence({ markdown, claims: [claim] })).toBe(
      "Checkout broke after the deploy."
    )
    expect(leadSentence({ markdown, claims: [] })).toBeNull()
    expect(leadSentence({ markdown: `- ${claim.text}`, claims: [claim] })).toBe(
      null
    )
  })

  it("numbers evidence chips without the E", () => {
    expect(evidenceNumeral("E6")).toBe("6")
  })

  it("names what was not checked and why", () => {
    const names = new Map([["loki-uid", "loki"]])
    expect(
      notCheckedLine(
        {
          name: "loki-uid",
          datasource: "loki-uid",
          reason: "unreachable",
          note: null,
        },
        names
      ).name
    ).toBe("loki")
    expect(
      notCheckedLine(
        { name: "logs", datasource: null, reason: "no_access", note: "Hidden" },
        names
      )
    ).toEqual({ name: "logs", why: "Hidden" })
  })
})

describe("moments", () => {
  const now = new Date("2026-12-03T18:00:00Z")

  it("shows today's moments as a clock and older ones with their day", () => {
    expect(momentText("2026-12-03T15:11:00Z", "UTC", now)).toBe("15:11")
    expect(momentText("2026-12-02T15:11:00Z", "UTC", now)).toBe("2 Dec 15:11")
    expect(momentText("2025-12-02T15:11:00Z", "UTC", now)).toBe(
      "2 Dec 2025 15:11"
    )
    expect(
      captionWindow("2026-12-03T14:49:00Z", "2026-12-03T15:49:00Z", "UTC", now)
    ).toBe("14:49 to 15:49")
  })

  it("takes the lead moment from the onset or the root cause", () => {
    expect(leadMoment({ causes: [cause()] }, "UTC", now)).toEqual({
      at: "2026-12-03T15:11:00Z",
      clock: "15:11",
      trigger: "deploy 2.14.0",
      label: "deploy 2.14.0 at 15:11",
    })
    expect(
      leadMoment(
        { onset: "2026-12-03T15:09:00Z", causes: [cause({ trigger: null })] },
        "UTC",
        now
      )?.label
    ).toBe("Started at 15:09")
    expect(leadMoment({ causes: [] }, "UTC", now)).toBeNull()
  })
})

describe("the lead evidence", () => {
  const items = evidenceItems({
    from: "2026-12-03T14:49:00Z",
    to: "2026-12-03T15:49:00Z",
    evidence: [
      { id: "evidence-1", title: "Errors" },
      { id: "evidence-2", title: "Pool" },
      { id: "evidence-3", title: "Top traces" },
    ],
  })

  it("prefers the cause's chart, then a claim's, then any chart", () => {
    const charts = (id: string) => id !== "evidence-3"
    expect(leadItem({ causes: [cause()] }, items, charts)?.id).toBe(
      "evidence-2"
    )
    expect(leadItem({ claims: [claim] }, items, charts)?.id).toBe("evidence-1")
    expect(
      leadItem(
        {
          causes: [
            cause({
              evidence: {
                panels: ["evidence-3"],
                facts: [],
                trace_ids: [],
                queries: [],
              },
            }),
          ],
        },
        items,
        charts
      )?.id
    ).toBe("evidence-1")
    expect(leadItem({}, [], charts)).toBeNull()
  })
})

describe("the finding table", () => {
  const root = {
    component: "checkout",
    kind: "deploy" as const,
    summary: "Deploy 2.14.0 broke checkout.",
  }

  it("states the cause with its mechanism and evidence", () => {
    expect(causeRow({ root_cause: root, causes: [cause()] })).toEqual({
      summary: "Deploy 2.14.0 broke checkout.",
      mechanism: "Retries exhausted the connection pool.",
      evidence: ["evidence-2"],
    })
    expect(
      causeRow({
        root_cause: root,
        causes: [
          cause({
            mechanism: root.summary,
            evidence: { facts: [], trace_ids: [], queries: [] },
          }),
        ],
        claims: [claim],
      })
    ).toEqual({
      summary: root.summary,
      mechanism: null,
      evidence: ["evidence-1"],
    })
    expect(causeRow({ root_cause: null })).toBeNull()
  })

  it("reads strength detail and what was ruled out from the ledger", () => {
    const hypotheses = [
      {
        text: "The deploy",
        status: "confirmed" as const,
        evidence: ["evidence-2"],
        detail: "Timing matches.",
      },
      {
        text: "Frontend retries",
        status: "ruled_out" as const,
        evidence: ["evidence-3"],
        detail: null,
      },
    ]
    expect(strengthDetail({ hypotheses })).toEqual({
      text: "Timing matches.",
      evidence: ["evidence-2"],
    })
    expect(strengthDetail({})).toBeNull()
    expect(ruledOutItems({ hypotheses, ruled_out: ["DNS"] })).toEqual([
      { text: "Frontend retries", evidence: ["evidence-3"] },
    ])
    expect(ruledOutItems({ ruled_out: ["DNS"] })).toEqual([
      { text: "DNS", evidence: [] },
    ])
  })

  it("says what the observation starts with", () => {
    expect(startsWithText({ cause: true, evidence: "E6", ledger: true })).toBe(
      "The observation starts with the cause, E6 and the ledger."
    )
    expect(startsWithText({ cause: true, evidence: null, ledger: false })).toBe(
      "The observation starts with the cause."
    )
    expect(
      startsWithText({ cause: false, evidence: "E6", ledger: true })
    ).toBeNull()
  })
})
