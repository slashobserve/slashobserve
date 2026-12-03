import { describe, expect, it } from "vitest"

import {
  buildBecameVersion,
  runPage,
  sawWorking,
  savedDashboardOf,
  type RunFacts,
  type RunPageMove,
  type RunPlace,
} from "./run-page"

const build = {
  saves: 2,
  panels: 2,
  planned_panels: 4,
  title: "Checkout",
  updated_at: "2026-11-06T10:00:30Z",
}

const asked: RunFacts = {
  id: "r1",
  intent: "ask",
  base_version: null,
  comment_id: null,
  state: "running",
  result_kind: "none",
  result_version: null,
  dashboard_id: null,
  build: null,
  chat_id: "c1",
  settled: null,
}

const building: RunFacts = { ...asked, build }

const saved: RunFacts = {
  ...asked,
  intent: "apply",
  state: "succeeded",
  result_kind: "version",
  result_version: 1,
  dashboard_id: "d1",
}

const answered: RunFacts = {
  ...asked,
  state: "succeeded",
  result_kind: "answer",
}

const revising: RunFacts = {
  ...asked,
  intent: "apply",
  base_version: 3,
  dashboard_id: "d1",
  build,
}

const working = ["queued", "running", "canceling"] as const
const stopped = ["failed", "canceled"] as const
const states = [...working, "succeeded", ...stopped] as const
const resultKinds = [
  "none",
  "version",
  "partial_version",
  "proposal",
  "suggestion",
  "observation",
  "answer",
] as const

const stay: RunPageMove = { move: "stay" }
const toChat: RunPageMove = {
  move: "replace",
  to: { kind: "chat", requestId: "r1" },
}
const toBuild: RunPageMove = {
  move: "replace",
  to: { kind: "build", requestId: "r1" },
}
const toDashboard: RunPageMove = {
  move: "replace",
  to: { kind: "dashboard", dashboardId: "d1", chatId: "c1" },
}

const buildPage: RunPlace = { kind: "build-page", shownBuild: false }
const showingBuild: RunPlace = { kind: "build-page", shownBuild: true }
const watchingChat: RunPlace = { kind: "chat-page", sawWorking: true }
const openedChat: RunPlace = { kind: "chat-page", sawWorking: false }
const pane: RunPlace = { kind: "pane" }

function from(place: RunPlace, run: RunFacts, own = true): RunPageMove {
  return runPage(run, { own, place })
}

describe("runPage on the build page", () => {
  it.each(working)(
    "keeps a %s build that has a panel on the build page",
    (state) => {
      expect(from(buildPage, { ...building, state })).toEqual(stay)
    }
  )

  it.each(working)(
    "sends a %s run with no panel yet to its chat page",
    (state) => {
      expect(from(buildPage, { ...asked, state })).toEqual(toChat)
    }
  )

  it.each(working)(
    "keeps a %s run whose shown build is being saved as a version",
    (state) => {
      expect(from(showingBuild, { ...asked, state })).toEqual(stay)
    }
  )

  it.each(["saved", "proposed"] as const)(
    "keeps a run that already settled %s while it finishes",
    (settled) => {
      expect(from(buildPage, { ...asked, settled })).toEqual(stay)
    }
  )

  it.each(["finding", "suggested", "ended"] as const)(
    "sends a run that settled %s with no build to its chat page",
    (settled) => {
      expect(from(buildPage, { ...asked, settled })).toEqual(toChat)
    }
  )

  it("never moves a working revision or investigation", () => {
    expect(from(buildPage, { ...revising, build: null })).toEqual(stay)
    expect(from(buildPage, { ...asked, kind: "investigate" })).toEqual(stay)
  })

  it("opens the saved dashboard with its chat when the build finished", () => {
    expect(from(buildPage, saved)).toEqual(toDashboard)
    expect(from(showingBuild, saved)).toEqual(toDashboard)
  })

  it("opens the dashboard also when the run saved an answer beside it", () => {
    expect(from(buildPage, { ...saved, result_kind: "answer" })).toEqual(
      toDashboard
    )
    expect(from(buildPage, { ...saved, result_kind: "observation" })).toEqual(
      toDashboard
    )
  })

  it("names the run as the chat when the run has no chat id", () => {
    expect(from(buildPage, { ...saved, chat_id: null })).toEqual({
      move: "replace",
      to: { kind: "dashboard", dashboardId: "d1", chatId: "r1" },
    })
    expect(from(buildPage, { ...saved, chat_id: undefined })).toEqual({
      move: "replace",
      to: { kind: "dashboard", dashboardId: "d1", chatId: "r1" },
    })
  })

  it("sends a proposal to its chat page, where it is applied", () => {
    const proposed = {
      ...saved,
      result_kind: "proposal" as const,
      result_version: null,
    }
    expect(from(buildPage, proposed)).toEqual(toChat)
    expect(from(watchingChat, proposed)).toEqual(stay)
    expect(from(pane, proposed)).toEqual(stay)
  })

  it.each(["answer", "observation", "suggestion", "none"] as const)(
    "sends a run that succeeded with %s and no version to its chat page",
    (result_kind) => {
      expect(
        from(buildPage, {
          ...answered,
          result_kind,
          dashboard_id: result_kind === "suggestion" ? "d1" : null,
        })
      ).toEqual(toChat)
    }
  )

  it("sends an answer about an existing dashboard to the chat, not the dashboard", () => {
    expect(from(buildPage, { ...answered, dashboard_id: "d1" })).toEqual(toChat)
  })

  it.each(stopped)(
    "keeps a %s build on the build page so it can be kept or continued",
    (state) => {
      expect(from(buildPage, { ...building, state })).toEqual(stay)
      expect(from(showingBuild, { ...asked, state })).toEqual(stay)
    }
  )

  it.each(stopped)(
    "opens the dashboard of a %s build once it is kept",
    (state) => {
      expect(
        from(buildPage, {
          ...building,
          state,
          result_kind: "partial_version",
          result_version: 1,
          dashboard_id: "d1",
        })
      ).toEqual(toDashboard)
    }
  )

  it("decides the same for an Admin reading someone else's build", () => {
    expect(from(buildPage, saved, false)).toEqual(toDashboard)
    expect(from(buildPage, asked, false)).toEqual(toChat)
  })
})

describe("runPage on the chat page", () => {
  it.each(working)(
    "opens the build page once a %s run it watched has a panel",
    (state) => {
      expect(from(watchingChat, { ...building, state })).toEqual(toBuild)
    }
  )

  it.each(working)("keeps a %s run with no panel yet", (state) => {
    expect(from(watchingChat, { ...asked, state })).toEqual(stay)
  })

  it("opens the dashboard when a build it watched finished without a build page", () => {
    expect(from(watchingChat, saved)).toEqual(toDashboard)
    expect(from(watchingChat, { ...saved, result_kind: "answer" })).toEqual(
      toDashboard
    )
  })

  it("keeps an answer on the chat page", () => {
    expect(from(watchingChat, answered)).toEqual(stay)
    expect(from(watchingChat, { ...answered, dashboard_id: "d1" })).toEqual(
      stay
    )
  })

  it.each(stopped)(
    "keeps a %s run where its build card and Try again are",
    (state) => {
      expect(from(watchingChat, { ...building, state })).toEqual(stay)
      expect(
        from(watchingChat, {
          ...building,
          state,
          result_kind: "partial_version",
          result_version: 1,
          dashboard_id: "d1",
        })
      ).toEqual(stay)
    }
  )

  it.each(states)(
    "never moves a %s run of the chat page the person opened",
    (state) => {
      for (const run of [building, saved, answered]) {
        expect(from(openedChat, { ...run, state })).toEqual(stay)
      }
    }
  )

  it.each(states)("never moves someone else's %s run", (state) => {
    for (const run of [building, saved]) {
      expect(from(watchingChat, { ...run, state }, false)).toEqual(stay)
    }
  })

  it("never moves a revision, a comment's run or an investigation", () => {
    expect(from(watchingChat, revising)).toEqual(stay)
    expect(
      from(watchingChat, {
        ...revising,
        state: "succeeded",
        result_kind: "version",
        result_version: 4,
      })
    ).toEqual(stay)
    expect(
      from(watchingChat, { ...revising, comment_id: "m1", state: "succeeded" })
    ).toEqual(stay)
    expect(from(watchingChat, { ...building, kind: "investigate" })).toEqual(
      stay
    )
  })
})

describe("runPage in a pane", () => {
  it.each(states)("never moves the page for a %s run", (state) => {
    for (const result_kind of resultKinds) {
      for (const run of [asked, building, saved]) {
        expect(from(pane, { ...run, state, result_kind })).toEqual(stay)
      }
    }
  })
})

describe("runPage for every state and result", () => {
  const places: RunPlace[] = [
    buildPage,
    showingBuild,
    watchingChat,
    openedChat,
    pane,
  ]
  it.each(states)("answers one move for a %s run anywhere", (state) => {
    for (const result_kind of resultKinds) {
      for (const place of places) {
        const move = from(place, { ...saved, state, result_kind })
        expect(["stay", "replace"]).toContain(move.move)
      }
    }
  })
})

describe("savedDashboardOf", () => {
  it.each<[RunFacts["result_kind"], number | null, string | null]>([
    ["version", 1, "d1"],
    ["partial_version", 1, "d1"],
    ["proposal", null, null],
    ["observation", 1, "d1"],
    ["answer", 1, "d1"],
    ["observation", null, null],
    ["answer", null, null],
    ["suggestion", null, null],
    ["none", null, null],
  ])("reads %s with version %s as %s", (result_kind, result_version, id) => {
    expect(
      savedDashboardOf({ result_kind, result_version, dashboard_id: "d1" })
    ).toBe(id)
  })
})

describe("buildBecameVersion", () => {
  it.each<[string, RunFacts, boolean]>([
    ["a build still held", building, false],
    ["a running run that gave up its build", asked, true],
    ["a run that settled saved", { ...building, settled: "saved" }, true],
    ["a saved version", saved, true],
    ["an answer", answered, false],
    [
      "a proposal",
      { ...saved, result_kind: "proposal", result_version: null },
      true,
    ],
    ["a stopped build", { ...building, state: "failed" }, false],
    [
      "a kept build",
      {
        ...building,
        state: "canceled",
        result_kind: "partial_version",
        result_version: 1,
        dashboard_id: "d1",
      },
      true,
    ],
  ])("is right for %s", (_name, run, expected) => {
    expect(buildBecameVersion(run)).toBe(expected)
  })
})

describe("sawWorking", () => {
  it.each(working)("is true for a %s run with no build", (state) => {
    expect(sawWorking({ state, build: null })).toBe(true)
  })

  it("is false once a build exists or the run ended", () => {
    expect(sawWorking({ state: "running", build })).toBe(false)
    for (const state of [...stopped, "succeeded"] as const) {
      expect(sawWorking({ state, build: null })).toBe(false)
    }
  })
})
