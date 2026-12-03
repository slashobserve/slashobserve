import { describe, expect, it } from "vitest"

import {
  applyHint,
  applyLabel,
  panelCountParts,
  proposalPreview,
  proposalView,
  queryCheckText,
  removalText,
  specDiffHeader,
  versionStepText,
  waitingStatus,
} from "./proposal-model"

const author = { kind: "user" as const, id: "u1", name: "Ishan" }
const priya = { kind: "user" as const, id: "u2", name: "Priya" }

const open = {
  state: "open" as const,
  awaits: "requester" as const,
  waiting_for: { kind: "requester" as const, person: author },
  merged_version: null,
  closed_by: null,
  author,
  allowed_actions: ["merge" as const, "discard" as const],
}

describe("panelCountParts", () => {
  it("lists only the counts that are not zero", () => {
    expect(
      panelCountParts({ added: 2, changed: 1, removed: 1, moved: 0 })
    ).toEqual([
      { kind: "added", text: "2 panels added" },
      { kind: "changed", text: "1 panel changed" },
      { kind: "removed", text: "1 panel removed" },
    ])
    expect(
      panelCountParts({ added: 0, changed: 0, removed: 0, moved: 0 })
    ).toEqual([])
  })
})

describe("versionStepText", () => {
  it("reads from the latest version to the one a merge makes", () => {
    expect(
      versionStepText({ state: "open", latest_version: 7, target_version: 8 })
    ).toBe("version 7 → 8")
    expect(
      versionStepText({ state: "merged", latest_version: 8, target_version: 8 })
    ).toBe("version 8")
    expect(
      versionStepText({
        state: "discarded",
        latest_version: 7,
        target_version: null,
      })
    ).toBeNull()
  })
})

describe("removalText", () => {
  it("spells out a removal and the comments it takes", () => {
    expect(
      removalText({ id: "spans", title: "Error spans", comments: 2 }, 7)
    ).toBe(
      "This removes the panel “Error spans” and its 2 comments. They stay in version 7."
    )
    expect(removalText({ id: "spans", title: "", comments: null }, 7)).toBe(
      "This removes the panel “spans”."
    )
  })
})

describe("proposalView", () => {
  it("reads an own proposal as ready", () => {
    expect(proposalView(open, "u1")).toEqual({
      status: "Proposal ready",
      tone: "warning",
      note: "Nothing changes until you apply.",
    })
  })

  it("names who an editors proposal waits for, the dashboard and the role", () => {
    const waiting = {
      ...open,
      awaits: "editors" as const,
      waiting_for: { kind: "editors" as const, person: priya },
      allowed_actions: ["discard" as const],
    }
    expect(proposalView(waiting, "u1", "Payments")).toEqual({
      status: "Waiting for Priya",
      tone: "warning",
      note: "You can comment on Payments but not edit it, so the proposal went to Priya, its editor, and to their Inbox.",
    })
    expect(
      proposalView(
        { ...waiting, waiting_for: { kind: "editors", person: null } },
        "u1"
      ).note
    ).toBe(
      "You can comment on this dashboard but not edit it, so the proposal went to its editors and to their Inbox."
    )
    expect(
      proposalView({ ...waiting, allowed_actions: ["merge", "discard"] }, "u1")
        .note
    ).toBe("The proposal went to Priya, its editor, and to their Inbox.")
    expect(
      proposalView(
        { ...waiting, waiting_for: { kind: "editors", person: null } },
        "u3"
      )
    ).toEqual({ status: "Waiting for an editor", tone: "warning", note: null })
  })

  it("reads a merged, discarded or withdrawn proposal", () => {
    expect(
      proposalView({ ...open, state: "merged", merged_version: 8 }, "u1").status
    ).toBe("Applied as version 8")
    expect(
      proposalView({ ...open, state: "discarded", closed_by: author }, "u1")
        .status
    ).toBe("Discarded")
    expect(
      proposalView(
        {
          ...open,
          state: "discarded",
          awaits: "editors",
          closed_by: author,
        },
        "u1"
      ).status
    ).toBe("Withdrawn")
    expect(
      proposalView(
        { ...open, state: "discarded", awaits: "editors", closed_by: priya },
        "u1"
      ).status
    ).toBe("Discarded")
  })
})

describe("specDiffHeader", () => {
  it("names the dashboard by its slug and the versions", () => {
    expect(
      specDiffHeader(
        { base_version: 7, target_version: 8 },
        "Checkout overview"
      )
    ).toBe("ObserveSpec · checkout-overview · v7 → v8")
    expect(
      specDiffHeader({ base_version: 7, target_version: null }, undefined)
    ).toBe("ObserveSpec · dashboard · v7")
  })
})

function panel(id: string, title: string, type = "timeseries") {
  return { id, title, type, gridPos: { x: 0, y: 0, w: 8, h: 6 } }
}

function change(
  id: string,
  title: string,
  kind: "added" | "changed" | "removed" | "moved",
  fields: string[] = [],
  comments: number | null = null
) {
  return { id, title, type: "timeseries", change: kind, fields, comments }
}

describe("proposalPreview", () => {
  const spec = {
    panels: [
      panel("orders", "Orders per minute"),
      panel("errors", "Checkout 5xx"),
      {
        id: "latency",
        type: "row",
        title: "Latency",
        panels: [panel("p95-route", "p95 latency by route")],
      },
      panel("pods", "Pods ready"),
    ],
  }

  it("draws the dashboard's panels in order, the removed ones last, with a note derived from each change", () => {
    const preview = proposalPreview({
      spec,
      target_version: 8,
      panel_changes: [
        change("errors", "Checkout 5xx", "changed", ["thresholds"]),
        change("p95-route", "p95 latency by route", "added"),
        change("spans", "Error spans (table)", "removed", [], 2),
      ],
      diff: [
        {
          op: "add",
          path: "/panels/errors/thresholds/1",
          to: { value: 20, color: "critical" },
        },
      ],
    })
    expect(preview).toEqual({
      unchanged: 0,
      tiles: [
        { id: "orders", title: "Orders per minute", change: null, note: null },
        {
          id: "errors",
          title: "Checkout 5xx",
          change: "changed",
          note: "Threshold 20 added",
        },
        {
          id: "p95-route",
          title: "p95 latency by route",
          change: "added",
          note: null,
        },
        { id: "pods", title: "Pods ready", change: null, note: null },
        {
          id: "spans",
          title: "Error spans (table)",
          change: "removed",
          note: "Not in version 8",
        },
      ],
    })
  })

  it("names a rename and the fields a change touches, and never invents a reason", () => {
    const preview = proposalPreview({
      spec,
      target_version: 8,
      panel_changes: [
        change("orders", "Orders per minute", "changed", [
          "queries",
          "title",
          "unit",
        ]),
        change("errors", "Checkout 5xx", "changed", ["thresholds"]),
        change("pods", "Pods ready", "moved"),
      ],
      diff: [
        {
          op: "replace",
          path: "/panels/orders/title",
          from: "Orders",
          to: "Orders per minute",
        },
        {
          op: "replace",
          path: "/panels/errors/thresholds/0/value",
          from: 10,
          to: 20,
        },
      ],
    })
    expect(preview.tiles.map((tile) => tile.note)).toEqual([
      "Renamed from “Orders”; queries and unit changed",
      "Thresholds changed",
      null,
      null,
    ])
  })

  it("keeps every changed panel and counts the unchanged ones left out", () => {
    const preview = proposalPreview(
      {
        spec,
        target_version: 8,
        panel_changes: [change("pods", "Pods ready", "changed", ["gridPos"])],
        diff: [],
      },
      2
    )
    expect(preview.tiles.map((tile) => tile.id)).toEqual(["orders", "pods"])
    expect(preview.unchanged).toBe(2)
    expect(preview.tiles[1]?.note).toBe("Size and place changed")
  })
})

describe("applyLabel and applyHint", () => {
  it("names the version an apply makes", () => {
    expect(applyLabel({ target_version: 8 })).toBe("Apply as version 8")
    expect(applyLabel({ target_version: null })).toBe("Apply")
  })

  it("explains when an apply needs the proposal page", () => {
    expect(applyHint({ mergeability: "current" })).toBeNull()
    expect(applyHint({ mergeability: "behind_clean" })).toBeNull()
    expect(applyHint({ mergeability: "behind_conflicting" })).toMatch(
      /choose what to keep/
    )
  })
})

describe("waitingStatus", () => {
  it("names the editor an open proposal waits for, and nothing otherwise", () => {
    const waiting = {
      state: "open" as const,
      waiting_for: { kind: "editors" as const, person: priya },
    }
    expect(waitingStatus(waiting)).toBe("Waiting for Priya")
    expect(
      waitingStatus({
        ...waiting,
        waiting_for: { kind: "editors", person: null },
      })
    ).toBe("Waiting for an editor")
    expect(waitingStatus(open)).toBeNull()
    expect(waitingStatus({ ...waiting, state: "merged" })).toBeNull()
  })
})

describe("queryCheckText", () => {
  it("counts the new queries that returned data", () => {
    expect(queryCheckText({ checked_panels: 2, panels_with_data: 2 })).toBe(
      "Every new query ran once before the proposal was made: 2 of 2 returned data."
    )
    expect(queryCheckText({ checked_panels: 3, panels_with_data: 1 })).toBe(
      "Every new query ran once before the proposal was made: 1 of 3 returned data."
    )
  })

  it("says nothing without a check or with no panel checked", () => {
    expect(queryCheckText(null)).toBeNull()
    expect(queryCheckText(undefined)).toBeNull()
    expect(
      queryCheckText({ checked_panels: 0, panels_with_data: 0 })
    ).toBeNull()
  })
})
