import { describe, expect, it } from "vitest"

import {
  headerShare,
  latestOwnAnswer,
  noAnswerToShare,
  notSharedItems,
  previewSummary,
  refusedTargetsText,
  restrictedText,
  sharedSummary,
  shareNote,
  shareTargetChoices,
  shareTargetText,
} from "./share-model"

const claim = { text: "x", figures: [], evidence: [], inferred: false }
const panel = { id: "evidence-1", title: "", datasources: [], from: "", to: "" }

describe("share preview texts", () => {
  it("names where the answer goes", () => {
    expect(
      shareTargetText({
        kind: "observation",
        id: "o1",
        thread_id: null,
        new_thread: true,
        on_the_page: true,
      })
    ).toBe("a new thread on the observation, and onto its page")
    expect(
      shareTargetText({
        kind: "dashboard",
        id: "d1",
        thread_id: "t1",
        new_thread: false,
        on_the_page: false,
      })
    ).toBe("the thread on the dashboard")
  })

  it("sums up what is shared and what is not", () => {
    expect(
      sharedSummary({ claims: [claim, claim], evidence: [panel, panel, panel] })
    ).toBe("2 claims · evidence E1 to E3")
    expect(sharedSummary({ claims: [], evidence: [] })).toBe("The answer only")
  })

  it("folds what was checked into the summary line, naming each source briefly", () => {
    const names = new Map([["prom-uid", "prom"]])
    expect(
      previewSummary(
        {
          claims: [claim, claim, claim, claim],
          evidence: [panel, panel, panel],
          checked: ["prom-uid", "ch"],
          not_checked: [
            {
              name: "loki",
              datasource: "loki",
              reason: "no_match",
              note: "no error lines matched",
            },
            {
              name: "per-request causality",
              datasource: null,
              reason: "out_of_scope",
              note: null,
            },
          ],
        },
        names
      )
    ).toBe(
      "4 claims · evidence E1 to E3 · Checked prom, ch · Not checked loki, per-request causality"
    )
  })

  it("lists what stays private, and restricted evidence with who cannot read it", () => {
    const restricted = {
      code: "restricted_content" as const,
      run_read: false,
      datasources: ["es"],
      evidence: ["evidence-4"],
      refused: false,
      readers_without_access: 2,
    }
    const names = new Map([["es", "es-payments"]])
    expect(
      notSharedItems({ not_shared: ["chat", "steps"], restricted }, names)
    ).toEqual([
      "Your earlier run and follow-ups in this chat",
      "The run's steps and the reads behind them",
      "E4 from es-payments: 2 people in the thread cannot read it",
    ])
    expect(
      notSharedItems(
        {
          not_shared: [],
          restricted: { ...restricted, readers_without_access: 0 },
        },
        names
      )
    ).toEqual(["E4 from es-payments: only Admins can read it"])
    expect(
      notSharedItems(
        { not_shared: ["usage"], restricted: { ...restricted, refused: true } },
        names
      )
    ).toEqual(["The run's cost"])
  })

  it("warns about restricted evidence and says when the share is refused", () => {
    expect(restrictedText(null)).toBeNull()
    expect(
      restrictedText({
        code: "restricted_answer",
        run_read: true,
        datasources: ["es-payments"],
        evidence: ["evidence-4"],
        refused: true,
        readers_without_access: 2,
      })
    ).toBe(
      "E4 reads a datasource only Admins can query; 2 people in the thread cannot read it. It can be shared only where only Admins read, so it stays here."
    )
  })
})

describe("share targets", () => {
  const target = {
    folder_id: "f",
    folder_title: "General",
    state: "open" as const,
    updated_at: "2026-12-03T14:49:00Z",
  }
  const restricted = {
    code: "restricted_answer" as const,
    run_read: true,
    datasources: [],
    evidence: [],
  }

  it("offers every target and disables the ones that would refuse", () => {
    const list = {
      targets: [
        { ...target, observation_id: "a", title: "Checkout", refused: true },
        { ...target, observation_id: "b", title: "Audit", refused: false },
      ],
      next_cursor: null,
      restricted,
    }
    expect(shareTargetChoices(list)).toEqual([
      {
        value: "a",
        label: "Observation: Checkout (cannot take this answer)",
        disabled: true,
      },
      { value: "b", label: "Observation: Audit", disabled: false },
    ])
    expect(refusedTargetsText(list)).toBe(
      "This answer read data only Admins can query, so it can be shared only into an observation only Admins read; the others are unavailable."
    )
  })

  it("says nothing when no target refuses", () => {
    const list = {
      targets: [
        { ...target, observation_id: "a", title: "Checkout", refused: false },
      ],
      next_cursor: null,
      restricted: null,
    }
    expect(refusedTargetsText(list)).toBeNull()
    expect(
      refusedTargetsText({
        targets: [{ ...list.targets[0]!, refused: true }],
        restricted: { ...restricted, run_read: false },
      })
    ).toBe(
      "This answer's evidence reads a datasource only Admins can query, so it can be shared only into an observation only Admins read, and none of these is one."
    )
  })
})

describe("the header Share button", () => {
  const run = (
    id: string,
    extra: Partial<Parameters<typeof latestOwnAnswer>[0][number]> = {}
  ) => ({
    id,
    status: "succeeded",
    investigation: false,
    requested_by: { id: "me" },
    ...extra,
  })

  it("shares the latest answered question of the viewer", () => {
    expect(
      latestOwnAnswer(
        [
          run("a"),
          run("b"),
          run("c", { investigation: true }),
          run("d", { status: "running" }),
          run("e", { requested_by: { id: "someone" } }),
        ],
        "me"
      )
    ).toBe("b")
    expect(latestOwnAnswer([run("a", { status: "failed" })], "me")).toBeNull()
  })

  const request = {
    dashboard_id: null,
    subject_observation_id: null,
    shared_thread_id: null,
    finding: { observation_id: null },
  }

  it("shares a Home answer into an observation, and a dashboard answer into its threads", () => {
    expect(headerShare(request, null)).toEqual({
      pick: { observation: "choose" },
      target: null,
    })
    expect(headerShare(request, { kind: "dashboard", id: "d1" })).toEqual({
      pick: {},
      target: "dashboard:d1",
    })
    expect(
      headerShare(
        {
          ...request,
          subject_observation_id: "o1",
          finding: { observation_id: "o2" },
        },
        null
      )
    ).toEqual({ pick: {}, target: "observation:o1" })
  })

  it("says why there is nothing to share", () => {
    expect(headerShare({ ...request, finding: null }, null)).toEqual({
      reason: noAnswerToShare,
    })
    expect(
      headerShare({ ...request, shared_thread_id: "t1" }, null)
    ).toHaveProperty("reason")
    expect(
      headerShare({ ...request, finding: { observation_id: "o1" } }, null)
    ).toEqual({
      reason:
        "This answer is saved in an observation, where the team reads it.",
    })
  })
})

describe("shareNote", () => {
  it("sends a trimmed line, and nothing for an empty one", () => {
    expect(shareNote("  Paging on this  ")).toEqual({ note: "Paging on this" })
    expect(shareNote("a\nb")).toEqual({ note: "a b" })
    expect(shareNote("   ")).toEqual({})
  })
})
