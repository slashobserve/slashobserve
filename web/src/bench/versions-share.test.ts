import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { dataPanel, frame, num, str } from "@/test/panel-frames"
import { panelData } from "@/test/panel-render"

import {
  headerShare,
  latestOwnAnswer,
  noAnswerToShare,
  notSharedItems,
  previewSummary,
  refusedTargetsText,
  restrictedText,
  shareNote,
  shareTargetChoices,
  shareTargetText,
  sharedSummary,
} from "./share-model"
import {
  clockRange,
  compareClaims,
  dayWord,
  figureParts,
  foldsIntoNewer,
  movedCountText,
  newerVersion,
  newestWindowFirst,
  niceCeiling,
  overlayPoints,
  sameWindowDayBefore,
  sharedRead,
  versionLabel,
} from "./versions"

type Claim = ReturnType<typeof componentSchemas.FindingClaim.parse>

const now = new Date("2026-12-01T12:00:00Z")

function claim(
  text: string,
  figures: [string, number, string | null, string | null][] = []
): Claim {
  return {
    text,
    inferred: false,
    evidence: [],
    figures: figures.map(([figure, value, unit, quantity]) => ({
      text: figure,
      value,
      unit,
      quantity,
    })),
  }
}

describe("versions", () => {
  it.each([
    ["2026-12-01T08:00:00Z", "Today", "08:00 today"],
    ["2026-11-30T08:00:00Z", "Yesterday", "08:00 yesterday"],
    ["2026-11-20T08:00:00Z", "20 Nov", "20 Nov 08:00"],
  ])("labels a version ending %s", (to, day, label) => {
    expect(dayWord(to, now, "UTC")).toBe(day)
    expect(
      versionLabel(
        { from: null, to, as_of: null, created_at: "2026-12-01T00:00:00Z" },
        now,
        "UTC"
      )
    ).toBe(label)
  })

  it("orders versions by window end then creation, and words their windows", () => {
    const versions = [
      {
        id: "a",
        from: null,
        to: null,
        as_of: null,
        created_at: "2026-12-01T09:00:00Z",
      },
      {
        id: "b",
        from: null,
        to: "2026-12-01T10:00:00Z",
        as_of: null,
        created_at: "2026-12-01T08:00:00Z",
      },
      {
        id: "c",
        from: null,
        to: "2026-12-01T10:00:00Z",
        as_of: null,
        created_at: "2026-12-01T08:30:00Z",
      },
    ]
    expect(newestWindowFirst(versions).map((version) => version.id)).toEqual([
      "c",
      "b",
      "a",
    ])
    expect(
      clockRange("2026-12-01T09:00:00Z", "2026-12-01T10:00:00Z", "UTC")
    ).toBe("09:00 to 10:00 UTC")
    expect(
      clockRange("2026-11-30T23:00:00Z", "2026-12-01T01:00:00Z", "UTC")
    ).toBe("30 Nov 23:00 to 01:00 UTC")
  })

  it("pairs claims across versions by quantity, then by text", () => {
    const left = [
      claim("Errors at 12%", [["12%", 12, "%", "error rate"]]),
      claim("Pool is full"),
      claim("Latency 300 ms", [["300 ms", 300, "ms", null]]),
      claim("Gone claim"),
    ]
    const right = [
      claim("New finding"),
      claim("Error rate 13%", [["13%", 13, "%", "Error  Rate"]]),
      claim("pool is   FULL"),
      claim("Latency 500 ms", [["500 ms", 500, "ms", null]]),
    ]
    const rows = compareClaims(left, right)
    expect(
      rows.map((row) => [
        row.left?.text ?? null,
        row.right?.text ?? null,
        row.moved,
      ])
    ).toEqual([
      [null, "New finding", false],
      ["Errors at 12%", "Error rate 13%", false],
      ["Pool is full", "pool is   FULL", false],
      [null, "Latency 500 ms", false],
      ["Latency 300 ms", null, false],
      ["Gone claim", null, false],
    ])
    expect(
      compareClaims(
        [claim("x", [["1 s", 1, "s", "p95"]])],
        [claim("y", [["2 ms", 2, "ms", "p95"]])]
      )[0]?.moved
    ).toBe(true)
    expect(
      compareClaims(
        [claim("same", [["1", 1, null, null]])],
        [
          claim("same", [
            ["1", 1, null, null],
            ["2", 2, null, null],
          ]),
        ]
      )[0]?.moved
    ).toBe(true)
    expect(
      compareClaims(
        [claim("same", [["10", 10, null, null]])],
        [claim("same", [["11", 11, null, null]])]
      )[0]?.moved
    ).toBe(false)
    expect(
      compareClaims(
        [claim("same", [["10", 10, null, null]])],
        [claim("same", [["20", 20, null, null]])]
      )[0]?.moved
    ).toBe(true)
  })

  it.each([
    [[], "No claim's numbers moved."],
    [[{ left: null, right: null, moved: true }], "1 claim's numbers moved."],
    [
      [
        { left: null, right: null, moved: true },
        { left: null, right: null, moved: true },
      ],
      "2 claims' numbers moved.",
    ],
  ])("counts moved claims (%#)", (rows, text) => {
    expect(movedCountText(rows)).toBe(text)
  })

  it("splits text around its figures", () => {
    expect(
      figureParts("p95 at 840 ms, up 3x", [
        { text: "840 ms" },
        { text: "" },
        { text: "missing" },
        { text: "3x" },
      ])
    ).toEqual([
      { text: "p95 at ", figure: false },
      { text: "840 ms", figure: true },
      { text: ", up ", figure: false },
      { text: "3x", figure: true },
    ])
  })

  it("finds the same single timeseries read in both versions", () => {
    const left = [
      dataPanel("stat"),
      dataPanel("timeseries", {
        id: "l",
        queries: [{ query: "a" }, { query: "b" }],
      }),
      dataPanel("timeseries", { id: "l2", queries: [{ query: "Rate(x)" }] }),
    ]
    const right = [
      dataPanel("timeseries", {
        id: "r",
        queries: [{ query: " rate(X) ", datasource: "ds" }],
      }),
    ]
    expect(sharedRead(left, right)).toEqual({ left: left[2], right: right[0] })
    expect(sharedRead(left, [])).toBeNull()
  })

  it("lays a single series over the window's start", () => {
    const from = "2026-12-01T10:00:00Z"
    const start = Date.parse(from)
    expect(
      overlayPoints(
        panelData(
          [
            frame([
              {
                name: "Time",
                type: "time",
                values: [start + 1000, start + 2000],
              },
              num("v", [1, null]),
            ]),
          ],
          { from }
        )
      )
    ).toEqual([{ offset: 1000, value: 1 }])
    expect(overlayPoints(panelData([], { from }))).toBeNull()
    expect(
      overlayPoints(panelData([frame([str("s", ["a"])])], { from }))
    ).toBeNull()
    expect(
      overlayPoints(
        panelData(
          [frame([{ name: "Time", type: "time", values: [1] }, num("v", [1])])],
          { from: "now-1h" }
        )
      )
    ).toBeNull()
    expect(
      overlayPoints(
        panelData(
          [
            frame([
              { name: "Time", type: "time", values: ["x"] },
              num("v", [1]),
            ]),
          ],
          { from }
        )
      )
    ).toBeNull()
  })

  it.each([
    [0, 1],
    [-3, 1],
    [7, 10],
    [180, 200],
    [240, 250],
    [0.04, 0.05],
  ])("rounds %d up to a nice axis top", (value, top) => {
    expect(niceCeiling(value)).toBeCloseTo(top)
  })

  it("moves a window back a day and follows newer versions", () => {
    expect(
      sameWindowDayBefore({
        from: "1970-01-02T00:00:00Z",
        to: "1970-01-03T00:00:00Z",
      })
    ).toEqual({ from: "0", to: "86400000" })
    expect(sameWindowDayBefore({ from: null, to: "x" })).toBeNull()
    expect(sameWindowDayBefore({ from: "x", to: "y" })).toBeNull()
    const versions = [
      { id: "a", state: "succeeded" as const },
      { id: "b", state: "running" as const },
    ]
    expect(newerVersion("a", versions)).toEqual(versions[1])
    expect(newerVersion("b", versions)).toBeNull()
    expect(newerVersion("z", versions)).toBeNull()
    expect(newerVersion("a", undefined)).toBeNull()
    expect([foldsIntoNewer("running"), foldsIntoNewer("succeeded")]).toEqual([
      false,
      true,
    ])
  })
})

type Preview = ReturnType<typeof componentSchemas.SharePreview.parse>

describe("sharing an answer", () => {
  it.each([
    [
      { kind: "dashboard", new_thread: false, on_the_page: false },
      "the thread on the dashboard",
    ],
    [
      { kind: "observation", new_thread: true, on_the_page: false },
      "a new thread on the observation",
    ],
    [
      { kind: "dashboard", new_thread: true, on_the_page: true },
      "a new thread on the dashboard, and onto its page",
    ],
  ] as const)("names the target %j", (target, text) => {
    expect(shareTargetText({ id: "x", thread_id: null, ...target })).toBe(text)
  })

  it("summarises what is and is not shared", () => {
    const evidence = (id: string) => ({
      id,
      title: "",
      datasources: [],
      from: "",
      to: "",
    })
    expect(sharedSummary({ claims: [], evidence: [] })).toBe("The answer only")
    expect(
      sharedSummary({
        claims: [claim("a")],
        evidence: [evidence("evidence-1")],
      })
    ).toBe("1 claim · evidence E1")
    expect(
      sharedSummary({
        claims: [claim("a"), claim("b")],
        evidence: [evidence("evidence-1"), evidence("evidence-2")],
      })
    ).toBe("2 claims · evidence E1 to E2")
    const names = new Map([
      ["p", "Prom"],
      ["l", "Loki"],
    ])
    expect(
      previewSummary(
        {
          claims: [],
          evidence: [],
          checked: ["p", "x"],
          not_checked: [
            { name: "l", datasource: "l", reason: "timed_out", note: null },
            {
              name: "Jaeger",
              datasource: null,
              reason: "unreachable",
              note: null,
            },
          ],
        },
        names
      )
    ).toBe("The answer only · Checked Prom, x · Not checked Loki, Jaeger")
  })

  const restricted = (
    patch: Partial<NonNullable<Preview["restricted"]>>
  ): NonNullable<Preview["restricted"]> => ({
    code: "restricted_content",
    run_read: false,
    datasources: [],
    evidence: [],
    refused: false,
    readers_without_access: 0,
    ...patch,
  })

  it("lists what stays behind, including restricted evidence", () => {
    const names = new Map([["p", "Prom"]])
    expect(
      notSharedItems({ not_shared: ["chat", "usage"], restricted: null }, names)
    ).toEqual([
      "Your earlier run and follow-ups in this chat",
      "The run's cost",
    ])
    expect(
      notSharedItems(
        {
          not_shared: [],
          restricted: restricted({ refused: true, evidence: ["evidence-1"] }),
        },
        names
      )
    ).toEqual([])
    expect(
      notSharedItems(
        {
          not_shared: ["steps"],
          restricted: restricted({
            evidence: ["evidence-1", "evidence-2"],
            datasources: ["p"],
            readers_without_access: 2,
          }),
        },
        names
      )
    ).toEqual([
      "The run's steps and the reads behind them",
      "E1, E2 from Prom: 2 people in the thread cannot read it",
    ])
    expect(
      notSharedItems(
        {
          not_shared: [],
          restricted: restricted({ evidence: ["evidence-1"] }),
        },
        names
      )
    ).toEqual(["E1: only Admins can read it"])
  })

  it.each([
    [null, null],
    [restricted({}), "The run read a datasource only Admins can query."],
    [
      restricted({ evidence: ["evidence-1"], readers_without_access: 1 }),
      "E1 reads a datasource only Admins can query; 1 person in the thread cannot read it.",
    ],
    [
      restricted({ evidence: ["evidence-1", "evidence-3"], refused: true }),
      "E1, E3 read a datasource only Admins can query. It can be shared only where only Admins read, so it stays here.",
    ],
  ])("explains restricted evidence (%#)", (value, text) => {
    expect(restrictedText(value)).toBe(text)
  })

  it("offers observations that can take the answer", () => {
    const target = (title: string, refused: boolean) => ({
      observation_id: title,
      title,
      state: "open" as const,
      folder_id: "f",
      folder_title: "F",
      updated_at: "",
      refused,
    })
    const targets = [target("A", false), target("B", true)]
    expect(shareTargetChoices({ targets })).toEqual([
      { value: "A", label: "Observation: A", disabled: false },
      {
        value: "B",
        label: "Observation: B (cannot take this answer)",
        disabled: true,
      },
    ])
    const rule = {
      code: "restricted_answer" as const,
      run_read: true,
      datasources: [],
      evidence: [],
    }
    expect(refusedTargetsText({ targets, restricted: null })).toBeNull()
    expect(refusedTargetsText({ targets, restricted: rule })).toBe(
      "This answer read data only Admins can query, so it can be shared only into an observation only Admins read; the others are unavailable."
    )
    expect(
      refusedTargetsText({
        targets: [target("B", true)],
        restricted: { ...rule, run_read: false },
      })
    ).toBe(
      "This answer's evidence reads a datasource only Admins can query, so it can be shared only into an observation only Admins read, and none of these is one."
    )
  })

  it("finds the viewer's latest answer", () => {
    const turns = [
      { id: "a", status: "succeeded", requested_by: { id: "me" } },
      { id: "b", status: "failed", requested_by: { id: "me" } },
      { id: "c", status: "succeeded", requested_by: { id: "you" } },
    ]
    expect(latestOwnAnswer(turns, "me")).toBe("a")
    expect(latestOwnAnswer(turns, "nobody")).toBeNull()
  })

  const request = (
    patch: Partial<Parameters<typeof headerShare>[0]>
  ): Parameters<typeof headerShare>[0] => ({
    dashboard_id: null,
    subject_observation_id: null,
    shared_thread_id: null,
    finding: { observation_id: null },
    ...patch,
  })

  it.each([
    [request({ finding: null }), null, { reason: noAnswerToShare }],
    [
      request({ shared_thread_id: "t" }),
      null,
      {
        reason:
          "This answer is already shared; its menu opens the thread or withdraws it.",
      },
    ],
    [request({}), null, { pick: { observation: "choose" }, target: null }],
    [
      request({ finding: { observation_id: "o" } }),
      null,
      {
        reason:
          "This answer is saved in an observation, where the team reads it.",
      },
    ],
    [request({ dashboard_id: "d" }), null, { pick: {}, target: "dashboard:d" }],
    [
      request({}),
      { kind: "dashboard", id: "d2" },
      { pick: {}, target: "dashboard:d2" },
    ],
    [
      request({
        subject_observation_id: "o1",
        finding: { observation_id: "o2" },
      }),
      null,
      { pick: {}, target: "observation:o1" },
    ],
    [
      request({
        subject_observation_id: "o1",
        finding: { observation_id: "o1" },
      }),
      null,
      {
        reason:
          "This answer is saved in an observation, where the team reads it.",
      },
    ],
  ] as const)("decides how the header shares (%#)", (value, about, share) => {
    expect(headerShare(value, about)).toEqual(share)
  })

  it("trims a share note", () => {
    expect(shareNote("  look \n here ")).toEqual({ note: "look here" })
    expect(shareNote("   ")).toEqual({})
  })
})
