import { describe, expect, it } from "vitest"

import { requestedCaption } from "./requested-block"

describe("requestedCaption", () => {
  const agent = { label: "Observe Agent for Priya", run_id: "r1" }

  it("names the agent, the person and the time of the run", () => {
    const at = new Date(2026, 10, 6, 20, 53).toISOString()
    expect(requestedCaption(agent, at)).toBe(
      "Requested by Observe Agent for Priya · from the run at 20:53"
    )
  })

  it("names the agent alone until the run is read", () => {
    expect(requestedCaption(agent, null)).toBe(
      "Requested by Observe Agent for Priya"
    )
  })

  it("says a person suggests a block they asked for", () => {
    expect(requestedCaption({ label: "Ishan", run_id: null }, null)).toBe(
      "Ishan suggests this block"
    )
  })
})
