import { describe, expect, it } from "vitest"

import {
  brushAnnotation,
  investigation,
  momentAnnotation,
} from "./lead-chart-model"

const moment = {
  at: "2026-12-03T15:11:00Z",
  clock: "15:11",
  trigger: "deploy 2.14.0",
  label: "deploy 2.14.0 at 15:11",
}

const finding = {
  id: "f1",
  from: "2026-12-03T14:49:00Z",
  to: "2026-12-03T15:49:00Z",
  created_at: "2026-12-03T15:50:00Z",
  actor: {
    kind: "user" as const,
    id: "u1",
    name: "Ada",
    origin: "web" as const,
    client: null,
    run_id: "r1",
    label: "Observe Agent for Ada",
  },
}

describe("lead chart marks", () => {
  it("marks the lead moment as a point and the selection as a band", () => {
    const point = momentAnnotation(moment, finding)
    expect(point).toMatchObject({
      time_from: moment.at,
      time_to: null,
      text: "deploy 2.14.0 at 15:11",
      created_by_name: "Ada",
    })
    const band = brushAnnotation({
      from: "2026-12-03T15:00:00Z",
      to: "2026-12-03T15:20:00Z",
    })
    expect(band).toMatchObject({
      time_from: "2026-12-03T15:00:00Z",
      time_to: "2026-12-03T15:20:00Z",
      actor: null,
    })
  })
})

describe("investigation", () => {
  it("asks about the moment over the answer's window", () => {
    expect(investigation(moment, finding, "UTC")).toEqual({
      prompt: "Investigate what started at 15:11 UTC, around deploy 2.14.0.",
      window: {
        from: String(Date.parse(finding.from)),
        to: String(Date.parse(finding.to)),
      },
    })
    expect(
      investigation({ ...moment, trigger: null }, finding, "UTC").prompt
    ).toBe("Investigate what started at 15:11 UTC.")
  })
})
