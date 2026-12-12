import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"

import type { ObserveRequest } from "./queries"
import {
  buildBecameVersion,
  runPage,
  savedDashboardOf,
  type RunPlace,
} from "./run-page"
import { requestOrigin } from "./request-origin"
import { runWords } from "./run-words"

function run(patch: Partially<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    kind: "build",
    intent: "ask",
    base_version: null,
    comment_id: null,
    dashboard_id: null,
    build: null,
    chat_id: null,
    ...patch,
  })
}

const build = { saves: 1, panels: 1, planned_panels: 2 }

describe("where a run's page goes", () => {
  it.each<[string, Partially<ObserveRequest>, RunPlace, unknown]>([
    [
      "a build page with no build yet goes back to the chat",
      { state: "queued" },
      { kind: "build-page", shownBuild: false },
      { move: "replace", to: { kind: "chat", requestId: "r1" } },
    ],
    [
      "a build page that showed a build stays while it works",
      { state: "running" },
      { kind: "build-page", shownBuild: true },
      { move: "stay" },
    ],
    [
      "a build page stays while the build is being saved",
      { state: "running", settled: "saved" },
      { kind: "build-page", shownBuild: false },
      { move: "stay" },
    ],
    [
      "a build page for an existing dashboard stays while it works",
      { state: "running", dashboard_id: "d1" },
      { kind: "build-page", shownBuild: false },
      { move: "stay" },
    ],
    [
      "a finished build opens its dashboard, chat named by the run",
      { state: "succeeded", result_kind: "version", dashboard_id: "d1" },
      { kind: "build-page", shownBuild: true },
      {
        move: "replace",
        to: { kind: "dashboard", dashboardId: "d1", chatId: "r1" },
      },
    ],
    [
      "a finished build that saved nothing goes to the chat",
      { state: "succeeded", result_kind: "proposal", dashboard_id: "d1" },
      { kind: "build-page", shownBuild: true },
      { move: "replace", to: { kind: "chat", requestId: "r1" } },
    ],
    [
      "a stopped build that saved part opens the dashboard",
      {
        state: "failed",
        result_kind: "partial_version",
        dashboard_id: "d1",
        chat_id: "c1",
      },
      { kind: "build-page", shownBuild: true },
      {
        move: "replace",
        to: { kind: "dashboard", dashboardId: "d1", chatId: "c1" },
      },
    ],
    [
      "a stopped build that saved nothing stays",
      { state: "failed", result_kind: "none" },
      { kind: "build-page", shownBuild: true },
      { move: "stay" },
    ],
    [
      "a run in a pane never moves",
      { state: "succeeded", result_kind: "version", dashboard_id: "d1" },
      { kind: "pane" },
      { move: "stay" },
    ],
  ])("%s", (_, patch, place, move) => {
    expect(runPage(run(patch), { place })).toEqual(move)
  })

  it.each<[Partially<ObserveRequest>, string | null]>([
    [{ result_kind: "version", dashboard_id: "d1" }, "d1"],
    [{ result_kind: "partial_version", dashboard_id: "d1" }, "d1"],
    [{ result_kind: "answer", dashboard_id: "d1", result_version: 2 }, "d1"],
    [{ result_kind: "observation", dashboard_id: "d1" }, null],
    [{ result_kind: "suggestion", dashboard_id: "d1" }, null],
    [{ result_kind: "none", dashboard_id: "d1" }, null],
  ])("finds the dashboard %j saved", (patch, dashboardId) => {
    expect(savedDashboardOf(run(patch))).toBe(dashboardId)
  })

  it.each<[Partially<ObserveRequest>, boolean]>([
    [{ state: "running" }, true],
    [{ state: "running", build }, false],
    [{ state: "canceling", build, settled: "proposed" }, true],
    [{ state: "running", build, settled: "finding" }, false],
    [{ state: "succeeded", result_kind: "version", dashboard_id: "d1" }, true],
    [{ state: "canceled", result_kind: "proposal" }, true],
    [{ state: "failed", result_kind: "none" }, false],
  ])("knows whether a build %j became a version", (patch, became) => {
    expect(buildBecameVersion(run(patch))).toBe(became)
  })
})

describe("request origins and words", () => {
  it.each([
    [{ kind: "investigate" as const, intent: "apply" as const }, "investigate"],
    [{ intent: "ask" as const }, "observe"],
    [{ intent: "apply" as const, base_version: null }, "observe"],
    [{ intent: "apply" as const, base_version: 2 }, "prompt"],
    [
      { intent: "apply" as const, base_version: 2, comment_id: "c1" },
      "comment",
    ],
  ])("names the origin of %j", (patch, origin) => {
    expect(
      requestOrigin({
        base_version: null,
        comment_id: null,
        ...patch,
      })
    ).toBe(origin)
  })

  it("hides the words of a redacted run", () => {
    expect(runWords({ prompt: "why", redacted: false })).toBe("why")
    expect(runWords({ prompt: "why", redacted: true })).toBeNull()
  })
})
